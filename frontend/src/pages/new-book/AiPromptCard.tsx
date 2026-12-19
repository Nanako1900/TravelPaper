import { useId, useState } from 'react'
import { Link } from 'react-router'
import { routes } from '@/app/paths'
import { Button, Card, StatusTag } from '@/components/ui'
import { copy } from '@/copy'

const t = copy.newBook.next.ai

type CopyState = 'idle' | 'copied' | 'failed'

/**
 * 让你的 AI 来建 — the primary way in: a sentence naming this book that the user
 * pastes into their own AI. AI connections arrive in a later milestone, so the
 * connection line always reads "还没连接 AI" and links to /me/ai.
 */
export function AiPromptCard({ title }: { title: string }) {
  const headingId = useId()
  const promptId = useId()
  const [state, setState] = useState<CopyState>('idle')
  const prompt = t.prompt(title)

  const copyPrompt = async () => {
    try {
      await navigator.clipboard.writeText(prompt)
      setState('copied')
    } catch {
      setState('failed')
    }
  }

  return (
    <Card as="section" aria-labelledby={headingId} className="flex flex-col gap-3 border-2 border-accent">
      <div className="flex items-center gap-2">
        <h3 id={headingId} className="m-0 text-section font-bold">
          {t.title}
        </h3>
        <StatusTag tone="accent">{t.tag}</StatusTag>
      </div>
      <p className="m-0 text-secondary text-ink-2">{t.body}</p>
      <figure className="m-0 flex flex-col gap-1">
        <figcaption className="text-label text-ink-3">{t.promptLabel}</figcaption>
        <p id={promptId} className="m-0 select-text rounded-control bg-accent-soft p-3 text-body text-ink">
          {prompt}
        </p>
      </figure>
      <Button variant="accent" block aria-describedby={promptId} onClick={() => void copyPrompt()}>
        {state === 'copied' ? t.copied : t.copy}
      </Button>
      <p role="status" className="m-0 text-secondary text-payable empty:hidden">
        {state === 'failed' ? t.copyFailed : ''}
      </p>
      <p className="m-0 flex flex-wrap items-center gap-x-2 text-secondary text-ink-2">
        <span>{t.notConnected}</span>
        <Link to={routes.connectAi()} className="inline-flex min-h-target items-center font-semibold">
          {t.connect}
        </Link>
      </p>
      <p className="m-0 text-label text-ink-3">{t.safety}</p>
    </Card>
  )
}
