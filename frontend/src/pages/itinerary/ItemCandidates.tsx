import { useId, useState } from 'react'
import { useAttachment } from '@/api/attachments'
import { useChoice } from '@/api/candidates'
import { isApiError } from '@/api/errors'
import type { Book, Candidate, Item, Member } from '@/api/types'
import { Button, MoneyRange, PhotoCredit, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { candidates as t } from '@/copy/candidates'
import { AuthImage } from '@/features/attachments'
import { useUndo } from '@/features/ledger/useUndo'
import { cn } from '@/lib/cn'
import { errorText, isConflict } from '@/lib/errors'
import { safeHttpUrl } from '@/lib/maps'
import { formatMonthDay, todayIn } from '@/lib/time'

interface Props {
  book: Book
  members: Member[]
  item: Item
  readOnly: boolean
  level: 2 | 3
}

function CandidatePhoto({ bookId, candidate }: { bookId: string; candidate: Candidate }) {
  const id = candidate.photo_ids[0] ?? null
  const photo = useAttachment(bookId, id)
  if (!id) return null
  return (
    <figure className="m-0 flex flex-col gap-1">
      {photo.data ? (
        <AuthImage
          bookId={bookId}
          url={photo.data.urls.thumb}
          alt={t.photoAlt(candidate.name)}
          className="aspect-[4/3] w-full rounded-control bg-muted object-cover"
        />
      ) : (
        <span className="block aspect-[4/3] w-full rounded-control bg-muted" />
      )}
      {photo.data?.photo && photo.data.photo.origin !== 'own' && (
        <figcaption>
          <PhotoCredit credit={photo.data.photo} />
        </figcaption>
      )}
    </figure>
  )
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col">
      <dt className="text-label text-ink-3">{label}</dt>
      <dd className="m-0 text-secondary break-words">{children}</dd>
    </div>
  )
}

interface CardProps {
  book: Book
  candidate: Candidate
  n: number
  total: number
  chosen: boolean
  action: React.ReactNode
}

/** One option, its facts in the same order as the others so they line up for comparing. */
function CandidateCard({ book, candidate: c, n, total, chosen, action }: CardProps) {
  const links = c.links.flatMap((l) => {
    const url = safeHttpUrl(l.url)
    return url ? [{ label: l.label.trim() || url, url }] : []
  })
  return (
    <li
      aria-label={t.option(n, total, c.name)}
      className={cn(
        'flex w-[78%] max-w-[320px] flex-none snap-start flex-col gap-2.5 rounded-card border bg-surface p-3',
        chosen ? 'border-accent' : 'border-line',
      )}
    >
      <CandidatePhoto bookId={book.id} candidate={c} />
      <p className="m-0 text-body font-bold">{c.name}</p>
      <dl className="m-0 flex flex-col gap-2">
        <Fact label={t.estimate}>
          {c.estimate ? (
            <>
              <MoneyRange value={c.estimate} book={book} />
              {c.estimate_per_person && ` ${t.perPerson}`}
            </>
          ) : (
            <span className="text-ink-3">{t.noEstimate}</span>
          )}
        </Fact>
        <Fact label={t.address}>
          {c.place?.address ? (
            <span className="select-text">{c.place.address}</span>
          ) : (
            <span className="text-ink-3">{c.place?.name ?? t.noAddress}</span>
          )}
        </Fact>
        {links.length > 0 && (
          <Fact label={t.links}>
            <span className="flex flex-col">
              {links.map((l) => (
                <a key={l.url} href={l.url} target="_blank" rel="noopener noreferrer" className="break-all">
                  {l.label}
                </a>
              ))}
            </span>
          </Fact>
        )}
        {c.note?.trim() && (
          <Fact label={t.note}>
            <span className="whitespace-pre-line">{c.note.trim()}</span>
          </Fact>
        )}
      </dl>
      <div className="mt-auto pt-1">{action}</div>
    </li>
  )
}

function Carousel({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <ul
      aria-label={label}
      className="-mx-page m-0 flex list-none snap-x snap-mandatory scroll-px-page gap-3 overflow-x-auto overscroll-x-contain px-page py-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
    >
      {children}
    </ul>
  )
}

/**
 * The options of an item still being decided (openapi Candidate, 0.10.0):
 * side by side, swiped sideways on a phone, each with 定下这个. Once one is
 * chosen the item reads as that one; the others fold away behind 看另外…,
 * where 改选 picks another, and 撤回决定 goes back to 待定. Each write is
 * drawn at once and put back if the server says no; a version conflict shows
 * the latest item with a line saying who changed it.
 */
export function ItemCandidates({ book, members, item, readOnly, level }: Props) {
  const list = item.candidates ?? []
  const choice = useChoice(book.id)
  const toast = useUndoToast()
  const undo = useUndo(book.id)
  const [showOthers, setShowOthers] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const [pending, setPending] = useState<string | null>(null)
  const headingId = useId()
  if (list.length === 0) return null

  const H = level === 2 ? 'h2' : 'h3'
  const nameOf = (id: string) =>
    id === book.me ? copy.common.you : (members.find((m) => m.id === id)?.name ?? t.someone)
  const send = (candidate: Candidate | null) => {
    setNotice(null)
    setPending(candidate?.id ?? 'withdraw')
    choice.mutate(
      { item, candidate },
      {
        onSuccess: ({ changeSetId }) => {
          setShowOthers(false)
          toast.show({ message: candidate ? t.done(candidate.name) : t.withdrawn, onUndo: undo(changeSetId) })
        },
        onError: (err) => {
          const current = isApiError(err) ? (err.details.current as Item | undefined) : undefined
          if (isConflict(err) && current) setNotice(t.conflict(nameOf(current.updated_by_member_id)))
          else toast.show({ message: errorText(err) })
        },
        onSettled: () => setPending(null),
      },
    )
  }
  const busy = choice.isPending
  const today = todayIn(book.timezone)
  const by = item.decide_by
  const noticeLine = notice && (
    <p role="alert" className="m-0 rounded-control bg-attention-faint px-3 py-2.5 text-secondary text-attention">
      {notice}
    </p>
  )
  const card = (c: Candidate, n: number, label: string) => (
    <CandidateCard
      key={c.id}
      book={book}
      candidate={c}
      n={n + 1}
      total={list.length}
      chosen={c.id === item.chosen_candidate_id}
      action={
        readOnly ? null : (
          <Button
            variant={item.undecided ? 'primary' : 'secondary'}
            block
            busy={busy && pending === c.id}
            disabled={busy}
            aria-label={t.named(label, c.name)}
            onClick={() => send(c)}
          >
            {label}
          </Button>
        )
      }
    />
  )

  if (item.undecided) {
    return (
      <section aria-labelledby={headingId} className="flex flex-col gap-2">
        <H id={headingId} className="m-0 text-section font-bold">
          {t.heading(list.length)}
        </H>
        {by && (
          <p className={cn('m-0 text-secondary', by < today ? 'text-payable' : 'text-attention')}>
            {by < today ? t.deadlinePassed(formatMonthDay(by)) : t.deadline(formatMonthDay(by))}
          </p>
        )}
        {noticeLine}
        <Carousel label={t.listLabel}>{list.map((c, n) => card(c, n, t.choose(item.type)))}</Carousel>
        {list.length > 1 && <p className="m-0 text-label text-ink-3">{t.compareHint}</p>}
      </section>
    )
  }

  const others = list.filter((c) => c.id !== item.chosen_candidate_id)
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-2">
      <H id={headingId} className="m-0 text-label font-semibold text-ink-3">
        {t.chosenHeading(list.length)}
      </H>
      {noticeLine}
      <div className="flex flex-wrap gap-x-4">
        {others.length > 0 && (
          <Button variant="link" aria-expanded={showOthers} onClick={() => setShowOthers((o) => !o)}>
            {showOthers ? t.hideOthers : t.showOthers(others.length)}
          </Button>
        )}
        {!readOnly && (
          <Button variant="link" busy={busy && pending === 'withdraw'} disabled={busy} onClick={() => send(null)}>
            {t.withdraw}
          </Button>
        )}
      </div>
      {showOthers && (
        <Carousel label={t.listLabel}>
          {list.map((c, n) => (c.id === item.chosen_candidate_id ? null : card(c, n, t.change)))}
        </Carousel>
      )}
    </section>
  )
}
