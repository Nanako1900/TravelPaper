import { useId, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { isApiError } from '@/api/errors'
import { MEMBER_ALREADY_CLAIMED, useAcceptInvite, type UnclaimedMember } from '@/api/invites'
import type { InviteCover } from '@/api/types'
import type { Me } from '@/api/types'
import { routes } from '@/app/paths'
import { BackLink, Button, MemberAvatar } from '@/components/ui'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'

const t = copy.join.claim
const NEW = 'new'

interface ClaimFormProps {
  token: string
  cover: InviteCover
  me: Me
  /** Someone else claimed the picked name first: re-read the list. */
  onTaken: () => void
}

/** "你是哪一位？" — pick an unclaimed name, or join under the account's name. */
export function ClaimForm({ token, cover, me, onTaken }: ClaimFormProps) {
  const navigate = useNavigate()
  const accept = useAcceptInvite(token)
  const [pick, setPick] = useState<string | null>(null)
  const [taken, setTaken] = useState(false)
  const hintId = useId()
  const picked = cover.unclaimed.find((m) => m.id === pick)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!pick) return
    setTaken(false)
    accept.mutate(
      { member: picked },
      {
        onSuccess: (result) => navigate(routes.today(result.book_id), { replace: true }),
        onError: (err) => {
          if (isApiError(err) && err.code === 'rule_violation' && err.details.rule === MEMBER_ALREADY_CLAIMED) {
            setTaken(true)
            setPick(null)
            onTaken()
          }
        },
      },
    )
  }

  const hint = picked ? t.hintClaim(picked.name) : pick === NEW ? t.hintNew(me.display_name) : t.hintNone
  const failure = taken ? t.taken : accept.isError ? errorText(accept.error) : null

  return (
    <main className="flex flex-col gap-5 px-page pb-10 pt-4">
      <BackLink to={routes.join(token)} />
      <div className="text-secondary text-ink-3">{t.loggedInAs(me.display_name)}</div>
      <div className="flex flex-col gap-2">
        <div className="text-label text-ink-3">{cover.title}</div>
        <h1 className="m-0 text-title font-bold">{t.title}</h1>
        <p className="m-0 text-body text-ink-2">{t.lead}</p>
      </div>
      <form noValidate onSubmit={submit} className="flex flex-col gap-4">
        <fieldset
          disabled={accept.isPending}
          className="m-0 flex flex-col gap-2 border-0 p-0 disabled:opacity-60"
          aria-describedby={hintId}
        >
          <legend className="sr-only">{t.listLabel}</legend>
          {cover.unclaimed.map((m) => (
            <Choice key={m.id} value={m.id} pick={pick} onPick={setPick} member={m} meta={t.unclaimedMeta}>
              {m.name}
            </Choice>
          ))}
          <Choice value={NEW} pick={pick} onPick={setPick} meta={t.asNewMeta}>
            {t.asNew(me.display_name)}
          </Choice>
        </fieldset>
        <p id={hintId} aria-live="polite" className="m-0 text-secondary text-ink-2">
          {hint}
        </p>
        {failure && (
          <p role="alert" className="m-0 text-secondary text-payable">
            {failure}
          </p>
        )}
        <Button type="submit" variant="primary" block disabled={!pick} busy={accept.isPending}>
          {accept.isPending ? t.entering : picked ? t.enterAs(picked.name) : t.enterNew(me.display_name)}
        </Button>
      </form>
      <p className="m-0 text-label text-ink-3">{t.footer}</p>
    </main>
  )
}

interface ChoiceProps {
  value: string
  pick: string | null
  onPick: (value: string) => void
  member?: UnclaimedMember
  meta: string
  children: React.ReactNode
}

/** One radio option drawn as a card; the native radio stays visible so state is not colour alone. */
function Choice({ value, pick, onPick, member, meta, children }: ChoiceProps) {
  const id = useId()
  return (
    <label
      htmlFor={id}
      className="flex min-h-target cursor-pointer items-center gap-3 rounded-card border border-line-strong bg-surface p-3 has-[:checked]:border-accent has-[:checked]:bg-accent-soft has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-accent"
    >
      <input
        id={id}
        type="radio"
        name="claim"
        value={value}
        checked={pick === value}
        onChange={() => onPick(value)}
        className="h-5 w-5 flex-none accent-accent"
      />
      {member ? (
        <MemberAvatar member={{ ...member, claimed: false }} />
      ) : (
        <span
          aria-hidden="true"
          className="inline-flex h-[30px] w-[30px] flex-none items-center justify-center rounded-full bg-divider font-semibold text-ink"
        >
          +
        </span>
      )}
      <span className="flex min-w-0 flex-col">
        <span className="text-body font-semibold">{children}</span>
        <span className="text-label text-ink-3">{meta}</span>
      </span>
    </label>
  )
}
