import { lazy, Suspense, useState } from 'react'
import { Link } from 'react-router'
import type { Book, Member } from '@/api/types'
import { routes } from '@/app/paths'
import { AvatarStack, Button, ButtonLink, ChevronLeftIcon } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { glassPill } from './hero'

const t = copy.today
const loadInviteSheet = () => import('./InviteSheet')
const InviteSheet = lazy(() => loadInviteSheet().then((m) => ({ default: m.InviteSheet })))

/** `onImage`: drawn over the cover (TodayFrame): white words, 设置 and 邀请 as frosted pills. */
export function TodayHeader({ book, members, onImage = false }: { book: Book; members: Member[]; onImage?: boolean }) {
  const [inviteOpen, setInviteOpen] = useState(false)
  const active = members.filter((m) => m.status === 'active')
  return (
    <header className={cn('flex items-center justify-between gap-3 px-page pt-4', onImage && 'tp-on-image')}>
      <div className="flex min-w-0 flex-col gap-0.5">
        {/* A 44px target that takes no more room than the small line it replaces. */}
        <Link
          to={routes.home()}
          className={cn(
            '-my-[13px] -ml-1 inline-flex min-h-target w-fit items-center gap-0.5 text-label font-medium no-underline',
            onImage ? 'tp-on-image' : 'text-ink-2',
          )}
        >
          <ChevronLeftIcon width={14} height={14} aria-hidden="true" />
          {t.allBooks}
        </Link>
        <div className="truncate text-[16px] font-semibold">{book.title}</div>
      </div>
      <div className="flex flex-none items-center gap-2.5">
        <AvatarStack members={active} />
        {onImage ? (
          <Link
            to={routes.settings(book.id)}
            aria-label={t.settingsLabel}
            className="inline-flex min-h-target items-center no-underline"
          >
            <span className={glassPill}>{t.settings}</span>
          </Link>
        ) : (
          <ButtonLink to={routes.settings(book.id)} variant="link" aria-label={t.settingsLabel} className="px-1">
            {t.settings}
          </ButtonLink>
        )}
        {!book.archived &&
          (onImage ? (
            <button
              type="button"
              onPointerDown={() => void loadInviteSheet()}
              onClick={() => setInviteOpen(true)}
              className="inline-flex min-h-target items-center"
            >
              <span className={glassPill}>{t.invite}</span>
            </button>
          ) : (
            <Button
              pill
              onPointerDown={() => void loadInviteSheet()}
              onClick={() => setInviteOpen(true)}
              className="font-medium"
            >
              {t.invite}
            </Button>
          ))}
      </div>
      {inviteOpen && (
        <Suspense fallback={null}>
          <InviteSheet bookId={book.id} onClose={() => setInviteOpen(false)} />
        </Suspense>
      )}
    </header>
  )
}
