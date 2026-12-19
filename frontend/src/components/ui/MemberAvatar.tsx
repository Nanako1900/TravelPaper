import type { Member } from '@/api/types'
import { copy } from '@/copy'
import { initial, memberBgClass } from '@/lib/avatar'
import { cn } from '@/lib/cn'

type AvatarMember = Pick<Member, 'id' | 'name' | 'color' | 'claimed'>

interface MemberAvatarProps {
  member: AvatarMember
  size?: 'sm' | 'md'
  className?: string
}

/** Round, first character of the name, background by Member.color (ui.md §6). */
export function MemberAvatar({ member, size = 'md', className }: MemberAvatarProps) {
  return (
    <span
      role="img"
      aria-label={copy.ui.avatarLabel(member.name, member.claimed)}
      className={cn(
        'inline-flex flex-none items-center justify-center rounded-full border-2 border-ground font-semibold text-white',
        size === 'md' ? 'h-[30px] w-[30px] text-label' : 'h-6 w-6 text-[11px]',
        memberBgClass(member.color),
        !member.claimed && 'opacity-60',
        className,
      )}
    >
      {initial(member.name)}
    </span>
  )
}

/** Overlapping avatars; collapses after `max`. */
export function AvatarStack({ members, max = 4 }: { members: AvatarMember[]; max?: number }) {
  const shown = members.slice(0, max)
  const rest = members.length - shown.length
  return (
    <span className="flex items-center">
      {shown.map((m, i) => (
        <MemberAvatar key={m.id} member={m} className={i > 0 ? '-ml-2' : undefined} />
      ))}
      {rest > 0 && (
        <span className="-ml-2 inline-flex h-[30px] min-w-[30px] items-center justify-center rounded-full border-2 border-ground bg-muted px-1 text-label font-semibold text-ink-2">
          <span aria-hidden="true">+{rest}</span>
          <span className="sr-only">{copy.ui.moreMembers(rest)}</span>
        </span>
      )}
    </span>
  )
}
