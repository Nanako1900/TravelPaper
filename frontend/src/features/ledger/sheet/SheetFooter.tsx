import { useEffect, useRef } from 'react'
import type { Expense } from '@/api/types'
import { Button, buttonClass } from '@/components/ui'
import { cn } from '@/lib/cn'
import { copy } from '@/copy'

const t = copy.ledger.sheet

interface Props {
  formId: string
  editing: Expense | null
  /** Just recorded: 再记一笔 and 完成 instead of 记下. */
  saved: boolean
  busy: boolean
  /** Why the last try did not go through, in plain words; the typed values stay. */
  error: string | null
  onAgain: () => void
  onFinish: () => void
  onDelete: () => void
}

/**
 * The sheet's footer, always in view right above the keyboard: the error of
 * the last try, then 记下 (busy while it goes, so a second tap does nothing).
 */
export function SheetFooter({ formId, editing, saved, busy, error, onAgain, onFinish, onDelete }: Props) {
  const againRef = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (saved) againRef.current?.focus()
  }, [saved])

  if (saved) {
    return (
      <div className="flex gap-2">
        <button
          ref={againRef}
          type="button"
          className={cn(buttonClass({ variant: 'primary' }), 'flex-1')}
          onClick={onAgain}
        >
          {t.saved.again}
        </button>
        <Button onClick={onFinish}>{t.saved.done}</Button>
      </div>
    )
  }
  return (
    <div className="flex flex-col gap-2">
      {error && (
        <p role="alert" className="m-0 text-secondary text-payable">
          {error}
        </p>
      )}
      <div className="flex gap-2">
        <Button type="submit" form={formId} variant="primary" className="flex-1" disabled={busy} aria-busy={busy}>
          {busy ? (editing ? t.saving : t.adding) : editing ? t.save : t.add}
        </Button>
        {editing && (
          <Button className="text-removed" disabled={busy} onClick={onDelete}>
            {t.delete}
          </Button>
        )}
      </div>
    </div>
  )
}
