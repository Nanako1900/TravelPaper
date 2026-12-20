import { useId, type ReactNode } from 'react'
import type { Member } from '@/api/types'
import { copy } from '@/copy'
import { initial, memberBgClass } from '@/lib/avatar'
import { cn } from '@/lib/cn'

const t = copy.ledger.sheet

interface Props {
  legend: string
  hint?: ReactNode
  error?: string
  /** radio: exactly one (谁付的); checkbox: any number (谁分). */
  type: 'radio' | 'checkbox'
  people: Member[]
  me: string
  /** Name of the native inputs, for radios that belong together. */
  name: string
  isChecked: (id: string) => boolean
  onToggle: (id: string) => void
}

/**
 * A row of tappable avatars, each a real radio or checkbox (hidden) so it
 * works with a screen reader and the keyboard. Chosen = dark ring and a
 * check mark; not chosen = faded, so it is never shown by color alone.
 */
export function PeoplePicker({ legend, hint, error, type, people, me, name, isChecked, onToggle }: Props) {
  const legendId = useId()
  // Label on the left of the avatars, not above: two such rows fit the first screen of a small phone.
  return (
    <div role="group" aria-labelledby={legendId} className="flex min-w-0 flex-col gap-1">
      <div className="flex min-w-0 items-center gap-2">
        <span id={legendId} className="w-12 flex-none text-secondary font-medium text-ink-2">
          {legend}
        </span>
        <div className="-mx-1 flex min-w-0 flex-1 gap-1 overflow-x-auto px-1 py-1">
          {people.map((m) => (
            <Person
              key={m.id}
              member={m}
              label={m.id === me ? t.payerYou(m.name) : m.name}
              short={m.id === me ? copy.common.you : m.name}
              type={type}
              name={name}
              checked={isChecked(m.id)}
              onChange={() => onToggle(m.id)}
            />
          ))}
        </div>
      </div>
      {hint && <p className="m-0 text-label text-ink-3">{hint}</p>}
      {error && (
        <p role="alert" className="m-0 text-secondary text-payable">
          {error}
        </p>
      )}
    </div>
  )
}

interface PersonProps {
  member: Member
  label: string
  short: string
  type: 'radio' | 'checkbox'
  name: string
  checked: boolean
  onChange: () => void
}

function Person({ member, label, short, type, name, checked, onChange }: PersonProps) {
  return (
    <label className="relative flex min-h-target w-[60px] flex-none cursor-pointer flex-col items-center gap-0.5 rounded-control py-1 has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-accent">
      <input
        type={type}
        name={name}
        checked={checked}
        onChange={onChange}
        aria-label={label}
        className="peer sr-only"
      />
      <span
        aria-hidden="true"
        className={cn(
          'relative inline-flex h-10 w-10 items-center justify-center rounded-full text-[15px] font-semibold text-white',
          memberBgClass(member.color),
          checked ? 'ring-2 ring-ink ring-offset-2 ring-offset-surface' : 'opacity-40',
        )}
      >
        {initial(member.name)}
        {checked && (
          <span className="absolute -right-1 -bottom-1 flex h-[18px] w-[18px] items-center justify-center rounded-full border-2 border-surface bg-ink text-[10px] leading-none text-white">
            ✓
          </span>
        )}
      </span>
      <span
        aria-hidden="true"
        className={cn(
          'max-w-full truncate text-label',
          checked ? 'font-semibold text-ink' : 'text-ink-3',
          !checked && type === 'checkbox' && 'line-through',
        )}
      >
        {short}
      </span>
    </label>
  )
}
