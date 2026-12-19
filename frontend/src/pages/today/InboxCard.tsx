import { Link } from 'react-router'
import { routes } from '@/app/paths'
import { ButtonLink } from '@/components/ui'
import { copy } from '@/copy'

const t = copy.today.inbox

/** 待整理: only shown when there is something waiting. */
export function InboxCard({ bookId, count }: { bookId: string; count: number }) {
  if (count <= 0) return null
  return (
    <section className="mx-page mt-5 flex items-center gap-3 rounded-card border border-line bg-surface px-4 py-3.5">
      <div className="flex min-w-0 flex-1 flex-col gap-[3px]">
        <h2 className="m-0 text-body font-semibold">{t.title(count)}</h2>
        <p className="m-0 text-label text-ink-3">{t.body}</p>
        <Link to={routes.connectAi()} className="flex min-h-target items-center text-secondary font-semibold">
          {t.askAi}
        </Link>
      </div>
      <ButtonLink to={routes.inbox(bookId)} variant="primary">
        {t.go}
      </ButtonLink>
    </section>
  )
}
