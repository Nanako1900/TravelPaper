import { useState, type ReactNode } from 'react'
import { copy } from '@/copy'
import { Button } from './Button'

interface ConflictNoticeProps {
  /** Who changed it, if known. */
  by?: string | null
  /** A short rendering of the other person's version. */
  theirs: ReactNode
  onUseTheirs: () => void
  onUseMine: () => void
  /** Label for "keep mine" when the action is not a plain save, e.g. "还是我来订". */
  mineLabel?: string
  busy?: boolean
}

/**
 * Version conflict (ui.md §7): say who just changed it, show their version,
 * and let the user choose. Neither choice is the default.
 */
export function ConflictNotice({
  by,
  theirs,
  onUseTheirs,
  onUseMine,
  mineLabel = copy.error.useMine,
  busy = false,
}: ConflictNoticeProps) {
  const [chose, setChose] = useState<'theirs' | 'mine' | null>(null)
  return (
    <div role="alert" className="flex flex-col gap-2 rounded-control bg-attention-faint px-3 py-2.5 text-attention">
      <p className="m-0 text-[14px] font-semibold">{by ? copy.error.conflictBy(by) : copy.error.conflictTitle}</p>
      <div className="text-secondary">
        <span className="font-medium">
          {copy.error.conflictTheirs}
          {copy.ui.diff.colon}
        </span>
        {theirs}
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          onClick={() => {
            setChose('theirs')
            onUseTheirs()
          }}
          disabled={busy}
          busy={busy && chose === 'theirs'}
        >
          {copy.error.useTheirs}
        </Button>
        <Button
          onClick={() => {
            setChose('mine')
            onUseMine()
          }}
          disabled={busy}
          busy={busy && chose === 'mine'}
        >
          {mineLabel}
        </Button>
      </div>
    </div>
  )
}
