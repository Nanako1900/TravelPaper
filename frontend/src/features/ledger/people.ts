import type { Id, Member } from '@/api/types'
import { copy } from '@/copy'

/** "你" for the viewer, the member's name otherwise, "有人" when unknown. */
export function nameOf(id: Id | null | undefined, me: Id, members: readonly Member[]): string {
  if (!id) return copy.activity.who.unknown
  if (id === me) return copy.common.you
  return members.find((m) => m.id === id)?.name ?? copy.activity.who.unknown
}

/** Active members in join order: who can pay and share. */
export function activeInOrder(members: readonly Member[]): Member[] {
  return members.filter((m) => m.status === 'active').sort((a, b) => a.order - b.order)
}
