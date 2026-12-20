import { useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from './client'
import { forgetLastBook, lastBook } from '@/lib/lastBook'
import { keys } from './keys'
import type { Book, InviteState, Member } from './types'

const enc = encodeURIComponent
const bookPath = (bookId: string) => `/books/${enc(bookId)}`
const memberPath = (bookId: string, memberId: string) => `${bookPath(bookId)}/members/${enc(memberId)}`

/**
 * Every write on 这本书的设置 (api.md 旅书, 同行人与邀请), as data so one
 * mutation serves them all. Versioned ones carry the version the user saw.
 */
export type SettingsWrite =
  | { kind: 'rename-book'; book: Book; title: string }
  | { kind: 'archive' | 'unarchive'; book: Book }
  | { kind: 'request-deletion' | 'approve-deletion' | 'cancel-deletion'; book: Book }
  | { kind: 'restore-book'; bookId: string }
  | { kind: 'add-member'; name: string }
  | { kind: 'rename-member'; member: Member; name: string }
  | { kind: 'leave'; member: Member }
  | { kind: 'request-removal' | 'approve-removal' | 'cancel-removal'; member: Member }
  | { kind: 'invite'; enabled: boolean; rotate?: boolean }

interface Call {
  path: string
  method: 'POST' | 'PATCH' | 'PUT' | 'DELETE'
  ifMatch?: number
  withoutIfMatch?: true
  body?: unknown
}

function bookCall(bookId: string, w: Extract<SettingsWrite, { book: Book }>): Call {
  const path = bookPath(bookId)
  const v = w.book.version
  switch (w.kind) {
    case 'rename-book':
      return { path, method: 'PATCH', ifMatch: v, body: { title: w.title } }
    case 'archive':
    case 'unarchive':
      return { path: `${path}/${w.kind}`, method: 'POST', ifMatch: v, body: {} }
    case 'request-deletion':
      return { path: `${path}/deletion`, method: 'POST', ifMatch: v, body: {} }
    case 'approve-deletion':
      return { path: `${path}/deletion/approve`, method: 'POST', ifMatch: v, body: {} }
    case 'cancel-deletion':
      return { path: `${path}/deletion`, method: 'DELETE', ifMatch: v }
  }
}

function memberCall(bookId: string, w: Extract<SettingsWrite, { member: Member }>): Call {
  const v = w.member.version
  const path = memberPath(bookId, w.member.id)
  switch (w.kind) {
    case 'rename-member':
      return { path, method: 'PATCH', ifMatch: v, body: { name: w.name } }
    case 'leave':
      return { path: `${bookPath(bookId)}/members/me/leave`, method: 'POST', ifMatch: v, body: {} }
    case 'request-removal':
      return { path: `${path}/removal`, method: 'POST', ifMatch: v, body: {} }
    case 'approve-removal':
      return { path: `${path}/removal/approve`, method: 'POST', ifMatch: v, body: {} }
    case 'cancel-removal':
      return { path: `${path}/removal`, method: 'DELETE', ifMatch: v }
  }
}

function callFor(bookId: string, w: SettingsWrite): Call {
  if ('book' in w) return bookCall(bookId, w)
  if ('member' in w) return memberCall(bookId, w)
  switch (w.kind) {
    case 'restore-book':
      // Restoring within 7 days carries no If-Match (api.md).
      return { path: `${bookPath(w.bookId)}/deletion`, method: 'DELETE', withoutIfMatch: true }
    case 'add-member':
      return { path: `${bookPath(bookId)}/members`, method: 'POST', body: { name: w.name } }
    case 'invite':
      return {
        path: `${bookPath(bookId)}/invite`,
        method: 'PUT',
        body: { enabled: w.enabled, rotate: w.rotate ?? false },
      }
  }
}

export interface SettingsWriteResult {
  data: unknown
  changeSetId: string | null
}

/** One mutation for the settings page. Everything about the book is refetched, and 我的旅书 and 提醒 too. */
export function useSettingsWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation<SettingsWriteResult, Error, SettingsWrite>({
    mutationFn: async (w) => {
      const call = callFor(bookId, w)
      const res = await request<unknown>(call.path, call)
      return { data: res.data, changeSetId: res.changeSetId }
    },
    onSuccess: (_res, w) => {
      if (w.kind === 'invite') qc.setQueryData<InviteState>(keys.invite(bookId), _res.data as InviteState)
      if (w.kind === 'leave') {
        // A book I left answers 404 from now on: drop what this device kept of it (README local cache),
        // so it never opens again from the copy, offline or at the next launch.
        void qc.cancelQueries({ queryKey: keys.book(bookId) })
        qc.removeQueries({ queryKey: keys.book(bookId) })
        if (lastBook() === bookId) forgetLastBook()
      } else void qc.invalidateQueries({ queryKey: keys.book(bookId) })
      void qc.invalidateQueries({ queryKey: keys.books })
      void qc.invalidateQueries({ queryKey: keys.attention })
    },
  })
}
