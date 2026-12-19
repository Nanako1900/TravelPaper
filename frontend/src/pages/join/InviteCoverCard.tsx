import type { InviteCover } from '@/api/invites'
import { AvatarStack } from '@/components/ui'
import { copy } from '@/copy'
import { daysBetween, formatDayLabel } from '@/lib/time'

const t = copy.join

/** 封面: who invited, where, which days, who is already in (product design §4.1 step 3). */
export function InviteCoverCard({ cover }: { cover: InviteCover }) {
  const nights = daysBetween(cover.start_date, cover.end_date)
  // AvatarStack wants Member-like entries; the cover only carries name and colour.
  const members = cover.members.map((m, i) => ({ ...m, id: String(i), claimed: true }))
  return (
    <div className="flex flex-col gap-4">
      <div className="text-label tracking-[0.08em] text-ink-3">{copy.common.appName}</div>
      <div className="flex flex-col gap-2">
        <p className="m-0 text-body text-ink-2">{t.invitedBy(cover.invited_by)}</p>
        <h1 className="m-0 text-title font-bold">{cover.title}</h1>
        <p className="tabular m-0 text-body text-ink-2">
          {t.span(formatDayLabel(cover.start_date), formatDayLabel(cover.end_date), nights)}
        </p>
      </div>
      {members.length > 0 && (
        <div className="flex items-center gap-3">
          <AvatarStack members={members} />
          <span className="text-secondary text-ink-2">{t.alreadyIn(members.map((m) => m.name))}</span>
        </div>
      )}
    </div>
  )
}
