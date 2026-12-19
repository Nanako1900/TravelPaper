import type { ChangeOp } from '@/api/types'
import { copy } from '@/copy'
import { opTitle } from '@/features/changes/describe'
import type { Confirmed } from './HeldGroup'

const t = copy.activity

/** After confirming a held group: what took effect, and what was skipped because someone changed it meanwhile. */
export function ConfirmOutcome({ done }: { done: Confirmed }) {
  const applied = done.result.results.filter((r) => r.outcome === 'applied').length
  const skipped = done.result.results.filter((r) => r.outcome === 'skipped')
  const titles = skipped
    .map((s) => done.ops.find((o) => o.id === s.op_id))
    .filter((o): o is ChangeOp => Boolean(o))
    .map(opTitle)
  return (
    <div
      role="status"
      className="flex flex-col gap-1 rounded-control bg-attention-faint px-3 py-2.5 text-secondary text-attention"
    >
      <p className="m-0 font-semibold">{done.text}</p>
      <p className="m-0">
        {applied > 0 ? t.held.outcome.applied(applied) : null}
        {skipped.length > 0 && (applied > 0 ? t.held.outcome.skipped(skipped.length) : t.held.outcome.none)}
        {titles.join(t.outcome.separator)}
      </p>
    </div>
  )
}
