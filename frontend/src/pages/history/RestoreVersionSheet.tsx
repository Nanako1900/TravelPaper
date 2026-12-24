import { useId, useState } from 'react'
import type { RestoreScope } from '@/api/history.types'
import { BottomSheet, Button, Choice, FieldGroup, FormFields } from '@/components/ui'
import { history as historyCopy } from '@/copy/history'

const t = historyCopy.restoreSheet

/** Product design §14: 行程、路段、预订和页面 by default; the ledger only when ticked. */
const SCOPES: RestoreScope[] = ['itinerary', 'bookings', 'pages', 'ledger']
const DEFAULT: RestoreScope[] = ['itinerary', 'bookings', 'pages']

interface Props {
  name: string
  busy: boolean
  onRestore: (scopes: RestoreScope[]) => void
  onClose: () => void
}

/** 整版恢复: choose the scopes; a snapshot of now is saved first, so it can be taken back. */
export function RestoreVersionSheet({ name, busy, onRestore, onClose }: Props) {
  const formId = useId()
  const [scopes, setScopes] = useState<ReadonlySet<RestoreScope>>(new Set(DEFAULT))
  const toggle = (s: RestoreScope) =>
    setScopes((cur) => {
      const next = new Set(cur)
      if (!next.delete(s)) next.add(s)
      return next
    })
  const none = scopes.size === 0
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={t.title(name)}
      footer={
        <Button type="submit" form={formId} variant="primary" block disabled={none} busy={busy}>
          {t.submit}
        </Button>
      }
    >
      <form
        id={formId}
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          if (!none) onRestore(SCOPES.filter((s) => scopes.has(s)))
        }}
      >
        <FormFields saving={busy} className="flex flex-col gap-4">
          <p className="m-0 text-secondary text-ink-2">{t.body}</p>
          <FieldGroup legend={t.scopes} hint={t.ledgerHint} error={none ? t.noScope : undefined}>
            <div className="flex flex-wrap gap-2">
              {SCOPES.map((s) => (
                <Choice key={s} type="checkbox" label={t.scope[s]} checked={scopes.has(s)} onChange={() => toggle(s)} />
              ))}
            </div>
          </FieldGroup>
        </FormFields>
      </form>
    </BottomSheet>
  )
}
