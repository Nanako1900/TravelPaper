import { describe, expect, it } from 'vitest'
import type { Attention } from '@/api/types'
import { inboxAttentionPath, inboxAttentionText, isInboxAttention } from './inboxAttention'

describe('inbox_pending 提醒', () => {
  const a = {
    kind: 'inbox_pending',
    target: { book_id: 'b1', type: 'attachment', id: 'a1' },
    subject: null,
    date: null,
    actor_member_id: null,
  } as unknown as Attention

  it('is worded without the file name and leads to that book’s 待整理', () => {
    expect(isInboxAttention(a)).toBe(true)
    expect(inboxAttentionText()).toBe('待整理里有一个文件等你归档')
    expect(inboxAttentionPath(a)).toBe('/b/b1/inbox')
    expect(isInboxAttention({ kind: 'booking_due' })).toBe(false)
  })
})
