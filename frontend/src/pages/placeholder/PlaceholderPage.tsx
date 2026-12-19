import { routes } from '@/app/paths'
import { ButtonLink, PageHeader } from '@/components/ui'
import { copy } from '@/copy'

export type PlaceholderName = keyof typeof copy.placeholder.pages

/** Stand-in for a page that is not built yet: names the page and its milestone. */
export function PlaceholderPage({ name, milestone }: { name: PlaceholderName; milestone: number }) {
  return (
    <div className="flex flex-col gap-4">
      <PageHeader title={copy.placeholder.pages[name]} />
      <div className="flex flex-col gap-3 px-page">
        {milestone > 0 && <p className="m-0 text-body text-ink-2">{copy.placeholder.body(milestone)}</p>}
        <ButtonLink to={routes.home()} variant="link">
          {copy.placeholder.home}
        </ButtonLink>
      </div>
    </div>
  )
}
