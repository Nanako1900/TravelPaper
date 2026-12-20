import { useId, useState } from 'react'
import { mcpAddress } from '@/api/ai'
import { Button, Card, SectionHeading } from '@/components/ui'
import { ai as aiCopy } from '@/copy/ai'

const t = aiCopy.steps

type CopyState = 'idle' | 'copied' | 'failed'

/** The three steps of product design §9.2: copy the address, add it to the AI client, sign in and choose. */
export function ConnectSteps({ more }: { more: boolean }) {
  const headingId = useId()
  const addressId = useId()
  const [state, setState] = useState<CopyState>('idle')
  const address = mcpAddress()

  const copyAddress = async () => {
    try {
      await navigator.clipboard.writeText(address)
      setState('copied')
    } catch {
      setState('failed')
    }
  }

  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id={headingId}>{more ? t.headingMore : t.heading}</SectionHeading>
      <Card>
        <ol className="m-0 flex list-none flex-col gap-4 p-0">
          <li className="flex flex-col gap-2">
            <h3 className="m-0 text-[15px] font-semibold">
              <span className="tabular text-ink-3">1 </span>
              {t.copyTitle}
            </h3>
            <p className="m-0 text-label text-ink-3">{t.addressLabel}</p>
            <code
              id={addressId}
              className="block select-all break-all rounded-control bg-muted px-3 py-2.5 font-mono text-[14px] text-ink"
            >
              {address}
            </code>
            <Button
              variant={more ? 'secondary' : 'accent'}
              className="self-start"
              aria-describedby={addressId}
              onClick={() => void copyAddress()}
            >
              {state === 'copied' ? t.copied : t.copy}
            </Button>
            <p role="status" className="m-0 text-secondary text-payable empty:hidden">
              {state === 'failed' ? t.copyFailed : ''}
            </p>
          </li>
          <li className="flex flex-col gap-1 border-t border-divider pt-4">
            <h3 className="m-0 text-[15px] font-semibold">
              <span className="tabular text-ink-3">2 </span>
              {t.addTitle}
            </h3>
            <p className="m-0 text-secondary text-ink-2">{t.addBody}</p>
          </li>
          <li className="flex flex-col gap-1 border-t border-divider pt-4">
            <h3 className="m-0 text-[15px] font-semibold">
              <span className="tabular text-ink-3">3 </span>
              {t.consentTitle}
            </h3>
            <p className="m-0 text-secondary text-ink-2">{t.consentBody}</p>
          </li>
        </ol>
      </Card>
    </section>
  )
}
