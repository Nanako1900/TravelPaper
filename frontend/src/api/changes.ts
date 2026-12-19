import { useMutation, useQueryClient } from '@tanstack/react-query'
import { request } from './client'
import { keys } from './keys'
import type { ChangeSet } from './types'

const enc = encodeURIComponent

/**
 * POST /books/{id}/changes/{cs}/revert — the "撤回" behind every undo toast.
 * Reverting is itself a new change set; everything in the book is refetched.
 */
export function useRevertChangeSet(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (changeSetId: string) =>
      request<ChangeSet>(`/books/${enc(bookId)}/changes/${enc(changeSetId)}/revert`, { method: 'POST', body: {} }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.book(bookId) }),
  })
}
