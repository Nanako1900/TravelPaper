import { useState } from 'react'
import { loginUrl, useMe } from '@/api/me'
import type { Book } from '@/api/types'
import { routes } from '@/app/paths'
import { buttonClass, ErrorState, LoadingRegion, PageHeader, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { DevLoginForm } from '@/features/auth/DevLoginForm'
import { NewBookForm } from './NewBookForm'
import { NextSteps } from './NextSteps'

const t = copy.newBook

/** /new 开一本: step 1 the form, step 2 "怎么把内容放进来" once the book exists. */
export function NewBookPage() {
  const me = useMe()
  const [created, setCreated] = useState<Book | null>(null)

  if (created) return <NextSteps book={created} />

  return (
    <main className="flex flex-col gap-4">
      <PageHeader backTo={routes.home()} title={t.title} />
      {me.isPending && <FormSkeleton />}
      {me.isError && (
        <div className="px-page">
          <ErrorState error={me.error} onRetry={() => void me.refetch()} />
        </div>
      )}
      {me.data === null && <NeedLogin />}
      {me.data && (
        <>
          <p className="m-0 px-page text-body text-ink-2">{t.lead}</p>
          <NewBookForm onCreated={setCreated} />
        </>
      )}
    </main>
  )
}

function FormSkeleton() {
  return (
    <LoadingRegion>
      <div className="flex flex-col gap-4 px-page">
        <Skeleton className="h-5 w-48" />
        <Skeleton className="h-[260px]" />
        <Skeleton className="h-11" />
        <Skeleton className="h-11" />
      </div>
    </LoadingRegion>
  )
}

function NeedLogin() {
  return (
    <div className="flex flex-col gap-4 px-page pb-10">
      <p className="m-0 text-body text-ink-2">{t.needLogin}</p>
      <a href={loginUrl(routes.newBook())} className={buttonClass({ variant: 'primary', block: true })}>
        {t.login}
      </a>
      {import.meta.env.DEV && <DevLoginForm />}
    </div>
  )
}
