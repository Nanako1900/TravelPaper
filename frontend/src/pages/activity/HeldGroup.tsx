import { useId, useState } from 'react'
import { appliedCount, useChangeSet, useConfirmHeld, useDecideHeld, useRevertChangeSet } from '@/api/changes'
import { isApiError } from '@/api/errors'
import type { SkippedOp } from '@/api/history.types'
import type { ChangeOp, ChangeSet } from '@/api/types'
import { Button, ErrorState, Skeleton, StatusTag, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { actorLabel, aiSummary, isAi, ownerName, phraseOps } from '@/features/changes/describe'
import { revertMessage } from '@/features/changes/revertMessage'
import { errorText } from '@/lib/errors'
import { formatTimestamp } from '@/lib/time'
import type { GroupContext } from './ChangeGroup'
import { OpRows } from './OpRows'

const t = copy.activity

/** What confirming a held group did, kept after the group leaves the held list. */
export interface Confirmed {
  text: string
  ops: ChangeOp[]
  /** How many operations took effect. */
  applied: number
  skipped: SkippedOp[]
}

interface Props {
  cs: ChangeSet
  ctx: GroupContext
  onConfirmed: (done: Confirmed) => void
}

const NONE: ReadonlySet<string> = new Set()

/**
 * A group held for its owner to confirm (等我确认, product design §9.4). The
 * owner sees every operation old → new; confirm stays off until all of them
 * are loaded (the list carries at most 20). Anyone else sees that it waits for
 * that person, and cannot decide.
 */
export function HeldGroup({ cs, ctx, onConfirmed }: Props) {
  const listId = useId()
  const toast = useUndoToast()
  const mine = cs.actor.member_id === ctx.people.me
  const owner = ownerName(cs, ctx.people)
  const [expanded, setExpanded] = useState(mine)
  const [wantAll, setWantAll] = useState(false)
  const [forbidden, setForbidden] = useState(false)
  const complete = cs.ops.length >= cs.op_count
  const detail = useChangeSet(ctx.bookId, cs.id, wantAll && !complete)
  const ops = complete ? cs.ops : (detail.data?.ops ?? cs.ops)
  const allLoaded = ops.length >= cs.op_count
  const confirm = useConfirmHeld(ctx.bookId)
  const decide = useDecideHeld(ctx.bookId)
  const revert = useRevertChangeSet(ctx.bookId)
  const busy = confirm.isPending || decide.isPending
  const text = aiSummary(cs) ?? phraseOps(cs.ops, cs.op_count)

  const failed = (err: unknown) => {
    if (isApiError(err) && err.code === 'forbidden') setForbidden(true)
    else toast.show({ message: errorText(err) })
  }

  const undo = (id: string | null) =>
    id
      ? () =>
          revert.mutate(id, {
            onSuccess: (res) => toast.show({ message: revertMessage(res) }),
            onError: (err) => toast.show({ message: errorText(err) }),
          })
      : undefined

  const onConfirm = () =>
    confirm.mutate(cs.id, {
      onSuccess: (res) => {
        const applied = appliedCount(res)
        const skipped = res.skipped ?? []
        const message =
          skipped.length === 0
            ? t.held.confirmed
            : applied === 0
              ? t.held.noneApplied
              : t.held.confirmedSome(applied, skipped.length)
        toast.show({ message, onUndo: applied > 0 ? undo(res.id) : undefined })
        if (skipped.length > 0) onConfirmed({ text, ops, applied, skipped })
      },
      onError: failed,
    })

  const onDiscard = () =>
    decide.mutate(
      { changeSetId: cs.id, decision: 'discard' },
      { onSuccess: () => toast.show({ message: t.held.discarded }), onError: failed },
    )

  const canDecide = mine && !ctx.readOnly && !forbidden
  return (
    <li className="flex flex-col gap-2 border-b border-divider px-4 py-3.5 last:border-b-0">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-label font-semibold text-ink-2">
          {actorLabel(cs.actor, ctx.people)} · {formatTimestamp(cs.created_at, ctx.timeZone)}
        </span>
        <StatusTag tone="neutral" className="py-0.5">
          {isAi(cs) ? t.viaAi(cs.op_count) : t.count(cs.op_count)}
        </StatusTag>
        <StatusTag tone="attention" className="py-0.5">
          {t.status.held}
        </StatusTag>
      </div>
      <p className="m-0 text-body">{text}</p>
      {expanded && (
        <OpRows
          id={listId}
          ops={ops}
          people={ctx.people}
          selectable={false}
          selected={NONE}
          onToggle={() => undefined}
          skipped={NONE}
        />
      )}
      {!allLoaded && (expanded || canDecide) && (
        <div className="flex flex-col gap-2">
          {detail.isError && (
            <ErrorState title={t.opsLoadFailed} error={detail.error} onRetry={() => void detail.refetch()} />
          )}
          {detail.isFetching && <Skeleton className="h-16" />}
          {!detail.isFetching && !detail.isError && (
            <Button
              className="self-start"
              onClick={() => {
                setWantAll(true)
                setExpanded(true)
              }}
            >
              {t.held.loadAll(cs.op_count)}
            </Button>
          )}
          {canDecide && (
            <p className="m-0 text-secondary text-attention">{t.held.notAllLoaded(ops.length, cs.op_count)}</p>
          )}
        </div>
      )}
      {forbidden && (
        <p role="alert" className="m-0 text-secondary text-attention">
          {t.held.forbidden(owner)}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button aria-expanded={expanded} aria-controls={listId} onClick={() => setExpanded((e) => !e)}>
          {expanded ? t.collapse : t.expand}
        </Button>
        {canDecide && (
          <>
            <Button variant="accent-outline" disabled={busy || !allLoaded} onClick={onConfirm}>
              {t.held.confirm}
            </Button>
            <Button disabled={busy} onClick={onDiscard}>
              {t.held.discard}
            </Button>
          </>
        )}
        {!mine && <span className="text-secondary text-attention">{t.held.waitingFor(owner)}</span>}
      </div>
    </li>
  )
}
