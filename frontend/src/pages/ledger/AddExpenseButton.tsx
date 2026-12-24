import { useEffect } from 'react'
import { Button } from '@/components/ui'
import { copy } from '@/copy'

/**
 * 记一笔 on the 账本, fixed at the bottom right where the thumb is, in the
 * same place as the 路上 buttons during the trip (those take over then).
 * The undo toast is lifted above it while it shows.
 */
export function AddExpenseButton({ onClick }: { onClick: () => void }) {
  useEffect(() => {
    const root = document.documentElement
    root.style.setProperty('--toast-lift', '52px')
    return () => {
      root.style.removeProperty('--toast-lift')
    }
  }, [])
  return (
    <div className="pointer-events-none fixed inset-x-0 bottom-[calc(76px+env(safe-area-inset-bottom)+var(--nav-status-h,0px))] z-30 mx-auto flex w-full max-w-content justify-end px-page print:hidden">
      <Button variant="primary" pill className="pointer-events-auto shadow-lg" onClick={onClick}>
        {copy.ledger.add}
      </Button>
    </div>
  )
}
