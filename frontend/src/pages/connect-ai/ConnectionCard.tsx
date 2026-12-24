import { useId, useState } from 'react'
import type { AiConnection } from '@/api/ai.types'
import type { BookListEntry } from '@/api/types'
import { BottomSheet, Button, Card, ConflictNotice, StatusTag, Switch } from '@/components/ui'
import { ai as aiCopy } from '@/copy/ai'
import { formatTimestamp } from '@/lib/time'
import { booksLine, scopeLine } from './describe'
import { ScopeSheet } from './ScopeSheet'
import { useConnectionActions } from './useConnectionActions'

const t = aiCopy.card

/** Timestamps on this page are not about a book, so they are shown in the viewer's own zone. */
const viewerZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone

function DisconnectSheet({
  conn,
  busy,
  onConfirm,
  onClose,
}: {
  conn: AiConnection
  busy: boolean
  onConfirm: () => void
  onClose: () => void
}) {
  const d = aiCopy.disconnectSheet
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={d.title(conn.client_name)}
      footer={
        <div className="flex flex-col gap-2">
          <Button variant="primary" block busy={busy} onClick={onConfirm}>
            {d.confirm}
          </Button>
          <Button block onClick={onClose}>
            {d.cancel}
          </Button>
        </div>
      }
    >
      <p className="m-0 text-body text-ink-2">{d.body}</p>
    </BottomSheet>
  )
}

/** One connection: client, when, last used, which books, read or write, the hold switch, and its actions. */
export function ConnectionCard({ conn, books }: { conn: AiConnection; books: BookListEntry[] | undefined }) {
  const headingId = useId()
  const zone = viewerZone()
  const g = useConnectionActions(conn)
  const [sheet, setSheet] = useState<{ kind: 'scope' | 'disconnect' } | null>(null)
  // Closes the sheet of this render only: a late answer to 断开 never closes one opened since.
  const close = () => setSheet((now) => (now === sheet ? null : now))
  const used = conn.last_used_at ? t.lastUsed(formatTimestamp(conn.last_used_at, zone)) : t.neverUsed

  return (
    <li aria-labelledby={headingId}>
      <Card className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-2">
          <h3 id={headingId} className="m-0 text-section font-bold">
            {conn.client_name}
          </h3>
          <StatusTag tone={conn.access === 'write' ? 'accent' : 'neutral'}>{t[conn.access]}</StatusTag>
        </div>
        <div className="flex flex-col gap-0.5">
          <p className="tabular m-0 text-secondary text-ink-3">
            {t.connectedAt(formatTimestamp(conn.created_at, zone))} · {used}
          </p>
          <p className="m-0 text-secondary text-ink-2">{booksLine(conn, books)}</p>
          {conn.can_create_books && <p className="m-0 text-secondary text-ink-2">{t.canCreate}</p>}
        </div>
        <Switch
          checked={conn.hold_changes}
          onChange={g.setHold}
          disabled={g.busy || conn.access === 'read'}
          label={t.hold}
          description={conn.access === 'read' ? t.holdReadOnly : conn.hold_changes ? t.holdOn : t.holdOff}
        />
        {g.conflict && (
          <ConflictNotice
            theirs={scopeLine(g.conflict.current, books)}
            onUseTheirs={g.takeTheirs}
            onUseMine={() => g.keepMine()}
            busy={g.busy}
          />
        )}
        <div className="flex flex-wrap gap-2">
          <Button onClick={() => setSheet({ kind: 'scope' })}>{t.editScope}</Button>
          <Button variant="link" className="px-2 text-payable" onClick={() => setSheet({ kind: 'disconnect' })}>
            {t.disconnect}
          </Button>
        </div>
        {sheet?.kind === 'scope' && <ScopeSheet conn={conn} onClose={close} />}
        {sheet?.kind === 'disconnect' && (
          <DisconnectSheet conn={conn} busy={g.busy} onConfirm={() => g.disconnect(close)} onClose={close} />
        )}
      </Card>
    </li>
  )
}
