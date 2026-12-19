import { useId, useState } from 'react'
import { useChangeSet } from '@/api/changes'
import type { ChangeOp, ChangeSet, RevertResult } from '@/api/types'
import { Button, ErrorState, Skeleton, StatusTag } from '@/components/ui'
import { copy } from '@/copy'
import { formatTimestamp } from '@/lib/time'
import { actorLabel, aiSummary, canUndo, isAi, opTitle, ownerName, phraseOps, type People } from './describe'
import { OpRows } from './OpRows'
import { useGroupActions } from './useGroupActions'

const t = copy.activity

export interface GroupContext {
  bookId: string
  timeZone: string
  people: People
  readOnly: boolean
}

interface ChangeGroupProps {
  cs: ChangeSet
  ctx: GroupContext
}

function StatusLabel({ cs }: { cs: ChangeSet }) {
  if (cs.status === 'applied') return null
  return (
    <StatusTag tone={cs.status === 'held' ? 'attention' : 'neutral'} className="py-0.5">
      {t.status[cs.status]}
    </StatusTag>
  )
}

function Outcome({ result, ops }: { result: RevertResult; ops: ChangeOp[] | undefined }) {
  const done = result.results.filter((r) => r.outcome === 'reverted').length
  const skipped = result.results.filter((r) => r.outcome === 'skipped')
  const titles = skipped.map((s) => ops?.find((o) => o.id === s.op_id)).filter((o): o is ChangeOp => Boolean(o))
  return (
    <p role="status" className="m-0 rounded-control bg-attention-faint px-3 py-2.5 text-secondary text-attention">
      {done > 0 && t.outcome.done(done)}
      {skipped.length > 0 && (
        <>
          {t.outcome.skipped(skipped.length)}
          {titles.map(opTitle).join(t.outcome.separator)}
        </>
      )}
    </p>
  )
}

/**
 * What a change set did, in words — the AI's own sentence when it wrote one,
 * otherwise phrased from the operations the list already carries — and all of
 * its operations. The list carries at most the first 20 (api.md), so the
 * detail is loaded only when every operation is needed and some are missing.
 */
function useWhat(cs: ChangeSet, ctx: GroupContext, needAll: boolean) {
  const complete = cs.ops.length >= cs.op_count
  const detail = useChangeSet(ctx.bookId, cs.id, needAll && !complete)
  const text = aiSummary(cs) ?? phraseOps(cs.ops, cs.op_count)
  const ops = complete ? cs.ops : detail.data?.ops
  return { text, ops, detail: complete ? null : detail }
}

/** A single manual save: one plain line — who, when, what. */
function PlainChange({ cs, ctx }: ChangeGroupProps) {
  const g = useGroupActions(ctx.bookId, cs.id)
  const what = useWhat(cs, ctx, false)
  const line = [actorLabel(cs.actor, ctx.people), formatTimestamp(cs.created_at, ctx.timeZone), what.text].join(' · ')
  return (
    <li className="flex items-center gap-3 border-b border-divider px-4 py-2.5 last:border-b-0">
      <p className="m-0 min-w-0 flex-1 text-secondary text-ink-2">{line}</p>
      <StatusLabel cs={cs} />
      {!ctx.readOnly && canUndo(cs) && (
        <Button variant="link" className="px-2" disabled={g.busy} onClick={() => g.revert()}>
          {t.undoOne}
        </Button>
      )}
    </li>
  )
}

/** A group (an AI's, or several operations): who, "经 AI · N 处", the summary, expandable, undoable. */
function GroupCard({ cs, ctx, held }: ChangeGroupProps & { held: boolean }) {
  const listId = useId()
  const g = useGroupActions(ctx.bookId, cs.id)
  const [expanded, setExpanded] = useState(false)
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set())
  const skipped = new Set(g.outcome?.results.filter((r) => r.outcome === 'skipped').map((r) => r.op_id))
  const what = useWhat(cs, ctx, expanded || skipped.size > 0)
  const { detail } = what
  const undoable = !held && !ctx.readOnly && canUndo(cs)
  const mine = cs.actor.member_id === ctx.people.me

  /** Show which operations were skipped, and clear the selection. */
  const afterRevert = (result: RevertResult) => {
    setSelected(new Set())
    if (result.results.some((r) => r.outcome === 'skipped')) setExpanded(true)
  }

  const toggle = (opId: string) =>
    setSelected((s) => {
      const next = new Set(s)
      if (!next.delete(opId)) next.add(opId)
      return next
    })

  return (
    <li className="flex flex-col gap-2 border-b border-divider px-4 py-3.5 last:border-b-0">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-label font-semibold text-ink-2">
          {actorLabel(cs.actor, ctx.people)} · {formatTimestamp(cs.created_at, ctx.timeZone)}
        </span>
        <StatusTag tone="neutral" className="py-0.5">
          {isAi(cs) ? t.viaAi(cs.op_count) : t.count(cs.op_count)}
        </StatusTag>
        <StatusLabel cs={cs} />
      </div>
      <p className="m-0 text-body">{what.text}</p>
      {g.outcome && <Outcome result={g.outcome} ops={what.ops} />}
      {expanded && detail?.isPending && <Skeleton className="h-16" />}
      {expanded && detail?.isError && (
        <ErrorState title={t.opsLoadFailed} error={detail.error} onRetry={() => void detail.refetch()} />
      )}
      {expanded && what.ops && (
        <OpRows
          id={listId}
          ops={what.ops}
          people={ctx.people}
          selectable={undoable}
          selected={selected}
          onToggle={toggle}
          skipped={skipped}
        />
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button aria-expanded={expanded} aria-controls={listId} onClick={() => setExpanded((e) => !e)}>
          {expanded ? t.collapse : t.expand}
        </Button>
        {undoable && selected.size > 0 && (
          <Button disabled={g.busy} onClick={() => g.revert([...selected], afterRevert)}>
            {t.undoSelected(selected.size)}
          </Button>
        )}
        {undoable && selected.size === 0 && (
          <Button disabled={g.busy} onClick={() => g.revert(undefined, afterRevert)}>
            {t.undoGroup}
          </Button>
        )}
        {held && !ctx.readOnly && mine && (
          <>
            <Button variant="accent-outline" disabled={g.busy} onClick={g.confirm}>
              {t.held.confirm}
            </Button>
            <Button disabled={g.busy} onClick={g.discard}>
              {t.held.discard}
            </Button>
          </>
        )}
        {held && !mine && (
          <span className="text-secondary text-attention">{t.held.waitingFor(ownerName(cs, ctx.people))}</span>
        )}
      </div>
    </li>
  )
}

/** One entry of 动态. */
export function ChangeGroup({ cs, ctx, held = false }: ChangeGroupProps & { held?: boolean }) {
  if (!held && !isAi(cs) && cs.op_count <= 1) return <PlainChange cs={cs} ctx={ctx} />
  return <GroupCard cs={cs} ctx={ctx} held={held} />
}
