import { useState } from 'react'
import { copy } from '@/copy'
import { Button } from './Button'

const t = copy.ui.shareLink

interface ShareLinkProps {
  url: string
  /** Shown in the share sheet. */
  title?: string
  /** Which button is the screen's primary one, if any (ui.md §6: one per screen). */
  primary?: boolean
}

type Outcome = 'copied' | 'failed' | null

function canShare(): boolean {
  return typeof navigator !== 'undefined' && typeof navigator.share === 'function'
}

/**
 * 分享… (the system share sheet, where the browser has one) and 复制链接, with
 * what happened in words. Without the browser's bars (the home-screen app) this
 * is the only way to pass a link on.
 */
export function ShareLink({ url, title, primary = false }: ShareLinkProps) {
  const [outcome, setOutcome] = useState<Outcome>(null)
  const share = canShare()
  const copyLink = async () => {
    try {
      await navigator.clipboard.writeText(url)
      setOutcome('copied')
    } catch {
      setOutcome('failed')
    }
  }
  const openSheet = async () => {
    setOutcome(null)
    try {
      await navigator.share({ url, title })
    } catch {
      // Closed without sharing, or refused: nothing to say; 复制链接 is next to it.
    }
  }
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-2">
        {share && (
          <Button variant={primary ? 'primary' : 'secondary'} onClick={() => void openSheet()}>
            {t.share}
          </Button>
        )}
        <Button variant={primary && !share ? 'primary' : 'secondary'} onClick={() => void copyLink()}>
          {t.copy}
        </Button>
      </div>
      <p role="status" className="m-0 text-secondary text-ink-3">
        {outcome === 'copied' ? t.copied : outcome === 'failed' ? t.failed : ''}
      </p>
    </div>
  )
}
