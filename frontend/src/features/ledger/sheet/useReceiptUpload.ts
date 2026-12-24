import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { refreshAttachments, uploadAttachment } from '@/api/attachments'
import { errorText } from '@/lib/errors'
import type { ReceiptState } from './SavedView'

/**
 * Upload the receipt picked in 记一笔 onto the new expense, in the expense's
 * own change set: one 撤回 takes back the expense and its receipt together.
 * `run` resolves to null once it is up, or why it is not in plain words.
 */
export function useReceiptUpload(bookId: string) {
  const qc = useQueryClient()
  const [state, setState] = useState<ReceiptState>('none')
  const run = async (file: File, expenseId: string, changeSet: string | null): Promise<string | null> => {
    setState('uploading')
    try {
      await uploadAttachment(bookId, file, {
        target: { type: 'expense', id: expenseId },
        changeSet: changeSet ?? undefined,
      })
      refreshAttachments(qc, bookId, true)
      setState('done')
      return null
    } catch (err) {
      const error = errorText(err)
      setState({ error })
      return error
    }
  }
  return { state, run, reset: () => setState('none') }
}
