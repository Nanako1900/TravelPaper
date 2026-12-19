import { useState } from 'react'
import { routes } from '@/app/paths'
import { BottomSheet, Button, ButtonLink } from '@/components/ui'
import { copy } from '@/copy'

const t = copy.itinerary.askAi

interface Props {
  open: boolean
  onClose: () => void
  bookTitle: string
  dayLabel: string
}

/** "让 AI 填": a sentence to copy to your own AI, and the way to connect one (product design §5.7). */
export function AskAiSheet({ open, onClose, bookTitle, dayLabel }: Props) {
  const [copied, setCopied] = useState(false)
  const prompt = t.prompt(bookTitle, dayLabel)
  const copyPrompt = () => {
    void navigator.clipboard
      ?.writeText(prompt)
      .then(() => setCopied(true))
      .catch(() => setCopied(false))
  }
  return (
    <BottomSheet open={open} onClose={onClose} title={t.title}>
      <div className="flex flex-col gap-3">
        <p className="m-0 text-secondary text-ink-2">{t.body}</p>
        <p className="m-0 rounded-control bg-muted px-3 py-2.5 text-body">{prompt}</p>
        <div className="flex flex-wrap gap-2">
          <Button variant="accent" onClick={copyPrompt}>
            {copied ? t.copied : t.copy}
          </Button>
          <ButtonLink to={routes.connectAi()}>{t.connect}</ButtonLink>
        </div>
      </div>
    </BottomSheet>
  )
}
