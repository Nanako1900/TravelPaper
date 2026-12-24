import { useEffect, useId, useRef } from 'react'
import type { Book, Member } from '@/api/types'
import { Button, buttonClass } from '@/components/ui'
import { copy } from '@/copy'
import { UploadList, useInboxCapture } from '@/features/attachments'
import { useExpenseSheet } from '@/features/ledger/sheet/useExpenseSheet'
import { cn } from '@/lib/cn'

const t = copy.today.actions

/**
 * 记一笔 and 拍一张, fixed at the bottom right of every book page while the
 * trip is under way (product design §6.1). 记一笔 opens the shared sheet;
 * its date defaults to today at the destination. 拍一张 opens the camera
 * and puts the picture into my 待整理 (§8.1); progress and failures show
 * just above the buttons, and a finished upload gets a 撤回 toast.
 */
export function OnTheRoadActions({ book, members }: { book: Book; members: Member[] }) {
  const sheet = useExpenseSheet(book, members)
  const { capture, uploads } = useInboxCapture(book.id)
  const camId = useId()
  const readOnly = book.archived
  // The undo toast sits where these buttons are: keep it above them (and above any upload rows) while they show.
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const root = document.documentElement
    const el = box.current
    const lift = () => root.style.setProperty('--toast-lift', `${(el?.offsetHeight ?? 48) + 4}px`)
    lift()
    const observer = typeof ResizeObserver === 'undefined' || !el ? null : new ResizeObserver(lift)
    if (el) observer?.observe(el)
    return () => {
      observer?.disconnect()
      root.style.removeProperty('--toast-lift')
    }
  }, [])
  return (
    <>
      <div
        ref={box}
        className="pointer-events-none fixed inset-x-0 bottom-[calc(76px+env(safe-area-inset-bottom)+var(--nav-status-h,0px))] z-40 [view-transition-name:tp-on-the-road] mx-auto flex w-full max-w-content flex-col items-end gap-2 px-page print:hidden"
      >
        {uploads.entries.length > 0 && (
          <div className="pointer-events-auto w-full max-w-[22rem] rounded-card border border-line bg-ground p-2">
            <UploadList uploads={uploads} />
          </div>
        )}
        <div role="group" aria-label={t.label} className="pointer-events-auto flex gap-2">
          <label
            htmlFor={camId}
            className={cn(
              buttonClass({ pill: true }),
              'cursor-pointer focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent',
              readOnly && 'pointer-events-none opacity-50',
            )}
          >
            {t.photo}
            <input
              id={camId}
              type="file"
              accept="image/*"
              capture="environment"
              className="sr-only"
              disabled={readOnly}
              onChange={(e) => {
                capture(e.target.files)
                e.target.value = ''
              }}
            />
          </label>
          <Button variant="primary" pill onClick={() => sheet.open({ kind: 'create' })}>
            {t.expense}
          </Button>
        </div>
      </div>
      {sheet.element}
    </>
  )
}
