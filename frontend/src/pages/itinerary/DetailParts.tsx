import { useState, type ReactNode } from 'react'
import { Button } from '@/components/ui'
import { itemDetail } from '@/copy/itemDetail'
import { cn } from '@/lib/cn'
import type { Fact } from './detailFacts'

const t = itemDetail.place

/** 复制: puts `text` on the clipboard and says, in place, whether it worked. */
export function CopyButton({ text, label, name }: { text: string; label: string; name?: string }) {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle')
  const copyText = () => {
    const done = navigator.clipboard?.writeText(text)
    if (!done) return setState('failed')
    done.then(
      () => setState('copied'),
      () => setState('failed'),
    )
  }
  return (
    <>
      <Button variant="link" aria-label={name} onClick={copyText}>
        {state === 'copied' ? t.copied : label}
      </Button>
      <span role="status" className={cn('text-label text-ink-3', state !== 'failed' && 'sr-only')}>
        {state === 'failed' ? t.copyFailed : state === 'copied' ? t.copied : ''}
      </span>
    </>
  )
}

/** A titled block of the detail. `level` follows the title's: h2 on the page, h3 in the wide panel. */
export function DetailSection({
  title,
  level,
  children,
  id,
}: {
  title: string
  level: 2 | 3
  children: ReactNode
  id?: string
}) {
  const H = level === 2 ? 'h2' : 'h3'
  return (
    <section aria-labelledby={id ? `${id}-h` : undefined} className="flex flex-col gap-2">
      <H id={id ? `${id}-h` : undefined} className="m-0 text-[15px] font-semibold">
        {title}
      </H>
      {children}
    </section>
  )
}

/** Label and value, one per line; a code someone reads out at a counter can be copied. */
export function FactList({ facts }: { facts: Fact[] }) {
  if (facts.length === 0) return null
  return (
    <dl className="m-0 grid grid-cols-[auto_minmax(0,1fr)] items-baseline gap-x-4 gap-y-1 rounded-control bg-muted px-3 py-2.5">
      {facts.map((f) => (
        <div key={f.label} className="contents">
          <dt className="text-secondary text-ink-3">{f.label}</dt>
          <dd className="m-0 flex min-h-7 flex-wrap items-baseline gap-x-3 text-body break-words">
            <span className={cn(f.tabular && 'tabular', f.copyable && 'font-semibold')}>{f.value}</span>
            {f.copyable && <CopyButton text={f.value} label={t.copy} name={t.copyNamed(f.label)} />}
          </dd>
        </div>
      ))}
    </dl>
  )
}
