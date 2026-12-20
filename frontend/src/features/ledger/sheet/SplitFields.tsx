import { useId } from 'react'
import { useWatch, type UseFormReturn } from 'react-hook-form'
import type { Member } from '@/api/types'
import { Field, FieldGroup, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { formatMoney, parseMoney, type MoneyBook } from '@/lib/money'
import { allocate } from '../engine'
import { exactGap, type ExpenseFormValues } from '../expenseForm'
import { chipClass } from './chip'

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

/** In 更多, 平分 covers both 所有人 and 只算一部分人: who is in is picked on the avatars (谁分). */
const MORE_MODES = ['equal', 'shares', 'exact', 'personal'] as const

/** 怎么分 (in 更多): 平分, by shares, by exact amounts, or only mine (product design §6.2). */
export function SplitFields({ form, people, me, book, visibility = null }: Props) {
  const { formState } = form
  const name = useId()
  const v = useWatch({ control: form.control }) as ExpenseFormValues
  const errors = formState.errors
  // A group-level error sits on `root` when the field names look like an array (member ids may start with a digit).
  const groupError = (key: 'shares' | 'exact') => {
    const e = errors[key] as { message?: string; root?: { message?: string } } | undefined
    return e?.root?.message ?? e?.message
  }
  const total = v.amount.trim() ? parseMoney(v.amount, v.currency) : null
  const fmt = (amount: number) => formatMoney({ amount, currency: v.currency }, book)
  const current = v.mode === 'subset' ? 'equal' : v.mode
  const pick = (mode: (typeof MORE_MODES)[number]) => {
    if (mode === current) return
    // Back to 平分 from another way: everyone again.
    if (mode === 'equal')
      form.setValue(
        'subset',
        people.map((m) => m.id),
        { shouldDirty: true },
      )
    form.setValue('mode', mode, { shouldDirty: true })
  }

  return (
    <FieldGroup legend={t.quick.splitMode} error={groupError('shares') ?? groupError('exact')}>
      {/* One row, no wrapping: chips without the native dot fit four on a small phone. */}
      <div className="flex gap-1.5">
        {MORE_MODES.map((mode) => {
          const off = visibility !== null && (mode === 'personal') !== (visibility === 'personal')
          return (
            <label
              key={mode}
              className={cn(chipClass(current === mode), 'flex-auto px-2', off && 'cursor-not-allowed opacity-40')}
            >
              <input
                type="radio"
                name={name}
                value={mode}
                className="sr-only"
                checked={current === mode}
                onChange={() => pick(mode)}
                disabled={off}
              />
              {t.modes[mode]}
            </label>
          )
        })}
      </div>
      {visibility !== null && <p className="m-0 text-secondary text-ink-3">{t.visibilityFixed}</p>}
      {v.mode === 'shares' && <SharesFields form={form} people={people} me={me} total={total} fmt={fmt} />}
      {v.mode === 'exact' && <ExactFields form={form} people={people} me={me} fmt={fmt} />}
    </FieldGroup>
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
