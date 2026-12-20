import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { refreshAttachments, uploadAttachment } from '@/api/attachments'
import type { AttachmentTarget } from '@/api/attachments.types'
import { isApiError } from '@/api/errors'
import type { Attachment } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { useUndo } from '@/features/ledger/useUndo'
import { errorText } from '@/lib/errors'
import { checkFile } from './fileChecks'

const t = copy.attachments

export type UploadStatus = 'waiting' | 'uploading' | 'failed' | 'rejected'

export interface UploadEntry {
  key: string
  file: File
  status: UploadStatus
  /** 0–1 while uploading. */
  progress: number
  /** A plain sentence when it was refused or failed. */
  error: string | null
}

export interface UploadsOptions {
  /** Where the files go; none = my 待整理. */
  target?: AttachmentTarget
  onUploaded?: (attachment: Attachment) => void
}

let nextKey = 0

/** A refused upload in words: a rule (`details.rule`), or a file the server could not take (`details.fields`). */
function failureText(err: unknown): string {
  if (isApiError(err) && err.code === 'rule_violation') {
    const rule = typeof err.details.rule === 'string' ? err.details.rule : ''
    return t.upload.rule[rule] ?? errorText(err)
  }
  const fields = isApiError(err) && Array.isArray(err.details.fields) ? (err.details.fields as unknown[]) : []
  if (isApiError(err) && err.code === 'invalid_request' && fields.some((f) => f === 'file' || f === 'mime'))
    return t.upload.invalidFile
  return errorText(err)
}

/**
 * A queue of uploads, one at a time, with progress, retry and plain messages.
 * Files that fail the type/size check never leave the device. One batch is
 * one change set, so a single 撤回 takes back everything just added.
 */
export function useUploads(bookId: string, opts: UploadsOptions = {}) {
  const qc = useQueryClient()
  const toast = useUndoToast()
  const undo = useUndo(bookId)
  const [entries, setEntries] = useState<UploadEntry[]>([])
  const queue = useRef<UploadEntry[]>([])
  const running = useRef(false)
  const batch = useRef<{ changeSet: string | null; count: number }>({ changeSet: null, count: 0 })
  const abort = useRef<AbortController | null>(null)
  const optsRef = useRef(opts)
  useEffect(() => {
    optsRef.current = opts
  })
  useEffect(() => () => abort.current?.abort(), [])

  const commitQueue = (next: UploadEntry[]) => {
    queue.current = next
    setEntries(next)
  }
  const update = (key: string, patch: Partial<UploadEntry>) =>
    commitQueue(queue.current.map((e) => (e.key === key ? { ...e, ...patch } : e)))
  const remove = (key: string) => commitQueue(queue.current.filter((e) => e.key !== key))

  const uploadOne = async (entry: UploadEntry) => {
    update(entry.key, { status: 'uploading', progress: 0, error: null })
    abort.current = new AbortController()
    try {
      const res = await uploadAttachment(bookId, entry.file, {
        target: optsRef.current.target,
        changeSet: batch.current.changeSet ?? undefined,
        signal: abort.current.signal,
        onProgress: (loaded, total) => update(entry.key, { progress: total > 0 ? loaded / total : 0 }),
      })
      remove(entry.key)
      batch.current = { changeSet: batch.current.changeSet ?? res.changeSetId, count: batch.current.count + 1 }
      refreshAttachments(qc, bookId, Boolean(optsRef.current.target))
      const message = optsRef.current.target ? t.toast.uploaded : t.toast.uploadedInbox(batch.current.count)
      toast.show({ message, onUndo: undo(batch.current.changeSet) })
      optsRef.current.onUploaded?.(res.attachment)
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return
      update(entry.key, { status: 'failed', error: failureText(err) })
    }
  }

  const pump = async () => {
    if (running.current) return
    running.current = true
    for (;;) {
      const next = queue.current.find((e) => e.status === 'waiting')
      if (!next) break
      await uploadOne(next)
    }
    running.current = false
    batch.current = { changeSet: null, count: 0 }
  }

  /** Check and queue a selection (from a file input, the camera, a drop). */
  const add = (files: FileList | File[] | null) => {
    const list = files ? Array.from(files) : []
    if (list.length === 0) return
    const added = list.map((file): UploadEntry => {
      const problem = checkFile(file)
      nextKey += 1
      return {
        key: `u${nextKey}`,
        file,
        status: problem ? 'rejected' : 'waiting',
        progress: 0,
        error: problem,
      }
    })
    commitQueue([...queue.current, ...added])
    void pump()
  }

  const retry = (key: string) => {
    update(key, { status: 'waiting', error: null, progress: 0 })
    void pump()
  }

  return { entries, add, retry, dismiss: remove, busy: entries.some((e) => e.status === 'uploading') }
}

export type Uploads = ReturnType<typeof useUploads>
