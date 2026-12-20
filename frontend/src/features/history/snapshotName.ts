import type { SnapshotEntry } from '@/api/history.types'
import type { Member } from '@/api/types'
import { history as historyCopy } from '@/copy/history'
import { formatMonthDay, formatTimestamp, timestampDate } from '@/lib/time'

const t = historyCopy.name

export interface NameContext {
  me: string
  members: Pick<Member, 'id' | 'name'>[]
  timeZone: string
}

export function personName(id: string | null, { me, members }: NameContext): string {
  if (!id) return t.someone
  if (id === me) return t.you
  return members.find((m) => m.id === id)?.name ?? t.someone
}

/**
 * A snapshot's name in words. Manual ones (and named 定稿) carry the name the
 * person gave; automatic ones have none (data-model.md Snapshot.name), so they
 * are named from their cause and time (product design §10.2).
 */
export function snapshotName(
  s: Pick<SnapshotEntry, 'kind' | 'name' | 'created_at' | 'created_by_member_id'>,
  ctx: NameContext,
): string {
  if (s.name) return s.name
  const when = formatTimestamp(s.created_at, ctx.timeZone)
  const date = formatMonthDay(timestampDate(s.created_at, ctx.timeZone))
  switch (s.kind) {
    case 'auto_ai':
      return t.auto_ai(personName(s.created_by_member_id, ctx), when)
    case 'auto_daily':
      return t.auto_daily(date)
    case 'auto_restore':
      return t.auto_restore(when)
    case 'auto_import':
      return t.auto_import(when)
    case 'final':
    case 'manual':
      return t.final(date)
  }
}
