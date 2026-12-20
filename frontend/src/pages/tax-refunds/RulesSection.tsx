import type { MoneyBook } from '@/lib/money'
import { formatMoney } from '@/lib/money'
import { SectionHeading } from '@/components/ui'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { JP_THRESHOLD, RULES_CHECKED_ON } from './rules'

const t = taxRefundsCopy.rules

/** Japan's rules in plain words, as product design §6.8 states them, with the date they were checked. */
export function RulesSection({ book }: { book: MoneyBook }) {
  return (
    <section aria-labelledby="tax-rules" className="flex flex-col gap-2 px-page pt-6">
      <SectionHeading id="tax-rules">{t.heading}</SectionHeading>
      <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5 text-secondary text-ink-2">
        {t.items(formatMoney(JP_THRESHOLD, book)).map((line) => (
          <li key={line}>{line}</li>
        ))}
      </ul>
      <p className="m-0 text-label text-ink-3">{t.checked(RULES_CHECKED_ON)}</p>
      <p className="m-0 flex flex-wrap items-center gap-x-3 text-label">
        <span className="text-ink-3">{t.sources}</span>
        {t.links.map((l) => (
          <a
            key={l.url}
            href={l.url}
            target="_blank"
            rel="noreferrer"
            className="inline-flex min-h-target items-center"
          >
            {l.label}
          </a>
        ))}
      </p>
    </section>
  )
}
