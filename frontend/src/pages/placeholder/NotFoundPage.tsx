import { routes } from '@/app/paths'
import { ButtonLink, PageHeader } from '@/components/ui'
import { copy } from '@/copy'

const t = copy.placeholder.notFound

/** Any unknown address, and a book that does not exist or that the viewer is not in (ui.md §7). */
export function NotFoundPage() {
  return (
    <main className="flex flex-1 flex-col gap-4 pb-10">
      <PageHeader title={t.title} />
      <div className="flex flex-col gap-3 px-page">
        <p className="m-0 text-body text-ink-2">{t.body}</p>
        <p className="m-0 text-secondary text-ink-3">{t.restore}</p>
        <ButtonLink to={routes.home()} variant="primary" className="mt-2 self-start">
          {t.home}
        </ButtonLink>
      </div>
    </main>
  )
}
