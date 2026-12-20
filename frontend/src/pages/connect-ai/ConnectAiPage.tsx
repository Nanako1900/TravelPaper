import { useAiConnections } from '@/api/ai'
import { useBooks } from '@/api/books'
import { routes } from '@/app/paths'
import { EmptyState, ErrorState, LoadingRegion, PageHeader, SectionHeading, Skeleton, StatusTag } from '@/components/ui'
import { ai as aiCopy } from '@/copy/ai'
import { ConnectionCard } from './ConnectionCard'
import { ConnectSteps } from './ConnectSteps'

const t = aiCopy

/** /me/ai 连接 AI (product design §9.2, ui.md §1): the MCP address, three steps, and my connections. */
export function ConnectAiPage() {
  const connections = useAiConnections()
  const books = useBooks()
  const items = connections.data?.items ?? []
  const has = items.length > 0

  const list = (
    <section aria-labelledby="ai-list-h" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="ai-list-h" aside={has && <StatusTag tone="neutral">{t.list.count(items.length)}</StatusTag>}>
        {t.list.heading}
      </SectionHeading>
      {connections.isPending && (
        <LoadingRegion>
          <div className="flex flex-col gap-3">
            <Skeleton className="h-[230px] rounded-card" />
            <Skeleton className="h-[230px] rounded-card" />
          </div>
        </LoadingRegion>
      )}
      {connections.isError && (
        <ErrorState title={t.list.loadFailed} error={connections.error} onRetry={() => connections.refetch()} />
      )}
      {connections.isSuccess && !has && <EmptyState message={t.list.empty} />}
      {has && (
        <ul className="m-0 flex list-none flex-col gap-3 p-0">
          {items.map((c) => (
            <ConnectionCard key={c.id} conn={c} books={books.data?.items} />
          ))}
        </ul>
      )}
    </section>
  )

  return (
    <main className="flex flex-col pb-10">
      <PageHeader title={t.title} backTo={routes.home()} />
      <p className="m-0 px-page pt-2 text-secondary text-ink-3">{t.intro}</p>
      {list}
      {/* Always in this slot, so its "已复制" state survives the list loading. */}
      {/* While the list loads, assume there is one (the usual case), so the steps do not change length. */}
      <ConnectSteps more={has || connections.isPending} />
    </main>
  )
}
