import { useWatch, type UseFormReturn } from 'react-hook-form'
import type { Member } from '@/api/types'
import { Choice, Field, FieldGroup, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { formatMoney, parseMoney, type MoneyBook } from '@/lib/money'
import { allocate } from '../engine'
import { exactGap, SPLIT_MODES, type ExpenseFormValues } from '../expenseForm'

const t = copy.ledger.sheet

interface Props {
  form: UseFormReturn<ExpenseFormValues>
  people: Member[]
  me: string
  book: MoneyBook
  /**
   * A saved expense stays personal or shared: the server refuses a switch
   * (`expense_visibility_fixed`), so the other side's choices are disabled.
   */
  visibility?: 'personal' | 'shared' | null
}

const label = (m: Member, me: string) => (m.id === me ? t.payerYou(m.name) : m.name)

/** 算谁的: the five ways to split (product design §6.2), each with a live preview. */
export function SplitFields({ form, people, me, book, visibility = null }: Props) {
  const { register, formState } = form
  const v = useWatch({ control: form.control }) as ExpenseFormValues
  const errors = formState.errors
  // A group-level error sits on `root` when the field names look like an array (member ids may start with a digit).
  const groupError = (key: 'subset' | 'shares' | 'exact') => {
    const e = errors[key] as { message?: string; root?: { message?: string } } | undefined
    return e?.root?.message ?? e?.message
  }
  const total = v.amount.trim() ? parseMoney(v.amount, v.currency) : null
  const fmt = (amount: number) => formatMoney({ amount, currency: v.currency }, book)

  return (
    <FieldGroup legend={t.split} error={groupError('subset') ?? groupError('shares') ?? groupError('exact')}>
      <div className="flex flex-wrap gap-2">
        {SPLIT_MODES.map((mode) => (
          <Choice
            key={mode}
            type="radio"
            value={mode}
            checked={v.mode === mode}
            label={t.modes[mode]}
            {...register('mode')}
            disabled={visibility !== null && (mode === 'personal') !== (visibility === 'personal')}
          />
        ))}
      </div>
      {visibility !== null && <p className="m-0 text-secondary text-ink-3">{t.visibilityFixed}</p>}
      {v.mode === 'equal' && total ? <EqualPreview n={people.length} total={total} fmt={fmt} /> : null}
      {v.mode === 'subset' && (
        <div className="flex flex-col gap-2">
          <p className="m-0 text-label text-ink-3">{t.subsetHint}</p>
          <div className="flex flex-wrap gap-2">
            {people.map((m) => (
              <Choice
                key={m.id}
                type="checkbox"
                value={m.id}
                checked={v.subset.includes(m.id)}
                label={label(m, me)}
                {...register('subset')}
              />
            ))}
          </div>
          {total && v.subset.length > 0 ? <EqualPreview n={v.subset.length} total={total} fmt={fmt} /> : null}
        </div>
      )}
      {v.mode === 'shares' && <SharesFields form={form} people={people} me={me} total={total} fmt={fmt} />}
      {v.mode === 'exact' && <ExactFields form={form} people={people} me={me} fmt={fmt} />}
      {v.mode === 'personal' && <p className="m-0 text-secondary text-ink-2">{t.personalHint}</p>}
    </FieldGroup>
  )
}

function EqualPreview({ n, total, fmt }: { n: number; total: number; fmt: (a: number) => string }) {
  const parts = allocate(
    total,
    Array.from({ length: n }, () => 1),
  )
  const low = Math.min(...parts)
  const high = Math.max(...parts)
  return (
    <p className="m-0 text-secondary text-ink-2 tabular">
      {low === high ? t.equalPreview(n, fmt(low)) : t.equalPreviewUneven(n, fmt(low), fmt(high))}
    </p>
  )
}

interface RowsProps {
  form: UseFormReturn<ExpenseFormValues>
  people: Member[]
  me: string
  fmt: (a: number) => string
}

function SharesFields({ form, people, me, total, fmt }: RowsProps & { total: number | null }) {
  const shares = useWatch({ control: form.control, name: 'shares' })
  const weights = people.map((m) => (/^\d+$/.test(shares[m.id]?.trim() ?? '') ? Number(shares[m.id]) : 0))
  const parts = total && weights.some((w) => w > 0) ? allocate(total, weights) : null
  return (
    <div className="flex flex-col gap-2">
      <p className="m-0 text-label text-ink-3">{t.sharesHint}</p>
      {people.map((m, i) => (
        <div key={m.id} className="flex items-end gap-3">
          <Field
            className="flex-1"
            label={t.sharesLabel(label(m, me))}
            error={form.formState.errors.shares?.[m.id]?.message}
          >
            {(f) => <input {...f} inputMode="numeric" className={inputClass} {...form.register(`shares.${m.id}`)} />}
          </Field>
          <span className="min-h-target w-28 pt-3 text-right text-secondary text-ink-3 tabular">
            {parts && (weights[i] ?? 0) > 0 ? t.sharesPreview(fmt(parts[i] ?? 0)) : ''}
          </span>
        </div>
      ))}
    </div>
  )
}

function ExactFields({ form, people, me, fmt }: RowsProps) {
  const v = useWatch({ control: form.control }) as ExpenseFormValues
  const gap = exactGap(v)
  let status = ''
  if (gap !== null) status = gap === 0 ? t.exactEven : gap > 0 ? t.exactShort(fmt(gap)) : t.exactOver(fmt(-gap))
  return (
    <div className="flex flex-col gap-2">
      <p className="m-0 text-label text-ink-3">{t.exactHint}</p>
      {people.map((m) => (
        <Field key={m.id} label={t.exactLabel(label(m, me))} error={form.formState.errors.exact?.[m.id]?.message}>
          {(f) => (
            <input
              {...f}
              inputMode="decimal"
              autoComplete="off"
              className={inputClass}
              {...form.register(`exact.${m.id}`)}
            />
          )}
        </Field>
      ))}
      <p
        aria-live="polite"
        className={gap === 0 ? 'm-0 text-secondary text-done' : 'm-0 text-secondary text-attention'}
      >
        {status}
      </p>
    </div>
  )
}
