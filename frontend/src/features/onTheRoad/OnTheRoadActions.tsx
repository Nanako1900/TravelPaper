import type { Book, Member } from '@/api/types'
import { Button } from '@/components/ui'
import { copy } from '@/copy'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'
import { useSnapPhoto } from './useSnapPhoto'

const t = copy.today.actions

/**
 * 记一笔 and 拍一张, fixed at the bottom right of every book page while the
 * trip is under way (product design §6.1). 记一笔 opens the shared sheet;
 * its date defaults to today at the destination.
 */
export function OnTheRoadActions({ book, members }: { book: Book; members: Member[] }) {
  const sheet = useExpenseSheet(book, members)
  const addExpense = () => sheet.open({ kind: 'create' })
  const snap = useSnapPhoto(book, addExpense)
  return (
    <>
      <div className="pointer-events-none fixed inset-x-0 bottom-[calc(76px+env(safe-area-inset-bottom))] z-40 mx-auto flex w-full max-w-content justify-end px-page">
        <div role="group" aria-label={t.label} className="pointer-events-auto flex gap-2">
          <Button pill onClick={snap} className="shadow-none">
            {t.photo}
          </Button>
          <Button variant="primary" pill onClick={addExpense}>
            {t.expense}
          </Button>
        </div>
      </div>
      {sheet.element}
    </>
  )
}
