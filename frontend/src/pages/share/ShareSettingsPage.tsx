import { useState } from 'react'
import type { ShareIncludeKey, ShareSettings } from '@/api/book.types'
import { useBook, useNamedMembers } from '@/api/books'
import { useShare } from '@/api/share'
import type { BookOverview } from '@/api/types'
import { routes } from '@/app/paths'
import {
  Button,
  Card,
  Choice,
  ConflictNotice,
  ErrorState,
  Field,
  FieldGroup,
  inputClass,
  LoadingRegion,
  PageHeader,
  Skeleton,
  Switch,
} from '@/components/ui'
import { copy } from '@/copy'
import { useBookId } from '@/layouts/useBookId'
import { useShareActions } from './useShareActions'

const s = copy.book.share
/** 手记 is never shared (openapi ShareInclude.journals is always false), so it has no switch. */
const INCLUDE_ORDER: ShareIncludeKey[] = ['stay_names', 'external_photos', 'ledger', 'tax_refunds']

function LinkBox({ share, busy, onRotate }: { share: ShareSettings; busy: boolean; onRotate: () => void }) {
  const [copied, setCopied] = useState<'ok' | 'failed' | null>(null)
  const url = share.url ?? ''
  const copyLink = async () => {
    try {
      await navigator.clipboard.writeText(url)
      setCopied('ok')
    } catch {
      setCopied('failed')
    }
  }
  return (
    <div className="flex flex-col gap-3">
      <Field label={s.link}>
        {(x) => <input {...x} readOnly value={url} className={inputClass} onFocus={(e) => e.currentTarget.select()} />}
      </Field>
      <div className="flex flex-wrap gap-2">
        <Button variant="primary" onClick={() => void copyLink()}>
          {s.copy}
        </Button>
        <a href={url} target="_blank" rel="noopener noreferrer" className="inline-flex min-h-target items-center px-2">
          {s.open}
        </a>
      </div>
      <p role="status" className="m-0 text-secondary text-ink-3">
        {copied === 'ok' ? s.copied : copied === 'failed' ? s.copyFailed : ''}
      </p>
      <div className="flex flex-col gap-1 border-t border-divider pt-3">
        <Button className="self-start" busy={busy} onClick={onRotate}>
          {s.rotate}
        </Button>
        <p className="m-0 text-label text-ink-3">{s.rotateHint}</p>
      </div>
    </div>
  )
}

interface OptionsProps {
  share: ShareSettings
  overview: BookOverview
  busy: boolean
  run: ReturnType<typeof useShareActions>['run']
}

function Options({ share, overview, busy, run }: OptionsProps) {
  const hasFinal = overview.book.baseline !== null
  return (
    <>
      <FieldGroup legend={s.mode} hint={hasFinal ? undefined : s.modeFinalNone}>
        <div className="flex flex-wrap gap-2">
          <Choice
            type="radio"
            name="share-mode"
            checked={share.mode === 'live'}
            label={s.modeLive}
            disabled={busy}
            onChange={() => run(share, { mode: 'live' })}
          />
          <Choice
            type="radio"
            name="share-mode"
            checked={share.mode === 'final'}
            label={s.modeFinal}
            disabled={busy || !hasFinal}
            onChange={() => run(share, { mode: 'final' })}
          />
        </div>
        <p className="m-0 text-label text-ink-3">{share.mode === 'live' ? s.modeLiveHint : s.modeFinalHint}</p>
      </FieldGroup>
      <Field label={s.expires} hint={s.expiresHint}>
        {(x) => (
          <input
            {...x}
            type="date"
            className={inputClass}
            value={share.expires_on ?? ''}
            disabled={busy}
            onChange={(e) => run(share, { expires_on: e.currentTarget.value || null })}
          />
        )}
      </Field>
      {(share.expires_on ?? share.expires_at) && (
        <Button className="self-start" disabled={busy} onClick={() => run(share, { expires_on: null })}>
          {s.expiresClear}
        </Button>
      )}
    </>
  )
}

function Includes({ share, busy, run }: Omit<OptionsProps, 'overview'>) {
  return (
    <section aria-labelledby="share-optional" className="flex flex-col gap-4">
      <h2 id="share-optional" className="m-0 text-section font-bold">
        {s.optional}
      </h2>
      {INCLUDE_ORDER.map((k) => (
        <Switch
          key={k}
          checked={share.include[k]}
          label={s.include[k]}
          description={s.includeHint[k]}
          disabled={busy}
          onChange={(v) => run(share, { include: { [k]: v } })}
        />
      ))}
    </section>
  )
}

function Lists() {
  return (
    <Card className="flex flex-col gap-3">
      <div>
        <h2 className="m-0 text-[15px] font-bold">{s.always}</h2>
        <p className="m-0 text-secondary text-ink-2">{s.alwaysList}</p>
      </div>
      <div>
        <h2 className="m-0 text-[15px] font-bold">{s.never}</h2>
        <ul className="m-0 list-disc pl-5 text-secondary text-ink-2">
          {s.neverList.map((x) => (
            <li key={x}>{x}</li>
          ))}
        </ul>
      </div>
    </Card>
  )
}

/** 只读链接 /b/:bookId/book/share (product design §7.5). Only a person, on the web. */
export function ShareSettingsPage() {
  const bookId = useBookId()
  const overview = useBook(bookId)
  const members = useNamedMembers(bookId, overview.data?.members)
  const share = useShare(bookId)
  const actions = useShareActions(bookId)
  const error = share.error ?? overview.error

  return (
    <div className="flex flex-col gap-4">
      <PageHeader title={s.title} backTo={routes.book(bookId)} />
      <p className="m-0 px-page text-secondary text-ink-2">{s.intro}</p>
      {error ? (
        <div className="px-page">
          <ErrorState error={error} onRetry={() => Promise.all([share.refetch(), overview.refetch()])} />
        </div>
      ) : !share.data || !overview.data ? (
        <LoadingRegion>
          <div className="flex flex-col gap-3 px-page">
            <Skeleton className="h-32 w-full rounded-card" />
            <Skeleton className="h-48 w-full rounded-card" />
          </div>
        </LoadingRegion>
      ) : (
        <div className="flex flex-col gap-4 px-page">
          {overview.data.book.archived && <p className="m-0 text-secondary text-ink-2">{s.archived}</p>}
          {actions.conflict && (
            <ConflictNotice
              by={members.find((m) => m.id === actions.conflict?.theirs.updated_by_member_id)?.name}
              theirs={s.theirs(actions.conflict.theirs.enabled)}
              onUseTheirs={actions.useTheirs}
              onUseMine={actions.useMine}
              busy={actions.busy}
            />
          )}
          <Card className="flex flex-col gap-4">
            <Switch
              checked={share.data.enabled}
              label={s.enabled}
              description={s.enabledHint}
              disabled={actions.busy}
              onChange={(v) => share.data && actions.run(share.data, { enabled: v })}
            />
            {share.data.enabled ? (
              <LinkBox
                share={share.data}
                busy={actions.busy}
                onRotate={() => share.data && actions.run(share.data, { rotate: true })}
              />
            ) : (
              <p className="m-0 text-secondary text-ink-3">{s.off}</p>
            )}
          </Card>
          <Card className="flex flex-col gap-4">
            <Options share={share.data} overview={overview.data} busy={actions.busy} run={actions.run} />
          </Card>
          <Card>
            <Includes share={share.data} busy={actions.busy} run={actions.run} />
          </Card>
          <Lists />
        </div>
      )}
    </div>
  )
}
