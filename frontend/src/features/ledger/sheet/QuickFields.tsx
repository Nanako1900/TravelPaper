import { useId, type ReactNode, type RefObject } from 'react'
import { useWatch, type UseFormReturn } from 'react-hook-form'
import { useRates } from '@/api/ledger'
import type { Book, Member } from '@/api/types'
import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import type { MoneyBook } from '@/lib/money'
import { CATEGORIES, type ExpenseFormValues } from '../expenseForm'
import { chipClass } from './chip'
import { EqualPreview } from './EqualPreview'
import { PeoplePicker } from './PeoplePicker'

const t = copy.ledger.sheet
const q = t.quick

/**
 * ASSUMPTION: besides the book's two currencies and those with a rate, a few
 * common ones to pick from; an expense in one without a rate is recorded and
 * shown as not convertible until someone agrees a rate.
 */
const OTHER_CURRENCIES = ['USD', 'EUR', 'GBP', 'HKD', 'KRW', 'TWD', 'SGD', 'THB']

type Form = UseFormReturn<ExpenseFormValues>

/** 金额, the largest text on the screen, with its currency one tap away. */
export function AmountField({
  form,
  book,
  amountRef,
}: {
  form: Form
  book: Book
  amountRef: RefObject<HTMLInputElement | null>
}) {
  const id = useId()
  const errorId = `${id}-error`
  const error = form.formState.errors.amount?.message
  const { ref, ...amount } = form.register('amount')
  const currency = useWatch({ control: form.control, name: 'currency' })
  const charged = useWatch({ control: form.control, name: 'charged' })
  const rates = useRates(book.id)
  const noRate =
    rates.isSuccess &&
    currency !== book.settle_currency &&
    !rates.data.rates.some((r) => r.currency === currency) &&
    !charged.trim()
  return (
    <div className="flex flex-col gap-1">
      <div className="flex items-center justify-between gap-2">
        <label htmlFor={id} className="text-secondary font-medium text-ink-2">
          {t.amount}
        </label>
        <CurrencyPicker form={form} book={book} />
      </div>
      <input
        id={id}
        {...amount}
        ref={(el) => {
          ref(el)
          amountRef.current = el
        }}
        inputMode="decimal"
        enterKeyHint="done"
        autoComplete="off"
        placeholder="0"
        aria-invalid={Boolean(error)}
        aria-describedby={error ? errorId : undefined}
        className="h-16 w-full min-w-0 rounded-control border border-line-strong bg-surface px-3 text-[36px] leading-none font-bold text-ink tabular placeholder:text-line-strong aria-[invalid=true]:border-payable"
      />
      {error && (
        <p id={errorId} role="alert" className="m-0 text-secondary text-payable">
          {error}
        </p>
      )}
      {noRate && <p className="m-0 text-secondary text-attention">{t.noRate(currency)}</p>}
    </div>
  )
}

/** The book's two currencies as chips (one tap), everything else in a small menu after them. */
function CurrencyPicker({ form, book }: { form: Form; book: Book }) {
  const name = useId()
  const currency = useWatch({ control: form.control, name: 'currency' })
  const rates = useRates(book.id)
  const main = [...new Set([book.local_currency, book.settle_currency])]
  const others = [
    ...new Set([...(rates.data?.rates.map((r) => r.currency) ?? []), currency, ...OTHER_CURRENCIES]),
  ].filter((c) => !main.includes(c))
  const pick = (c: string) => form.setValue('currency', c, { shouldDirty: true })
  const isOther = !main.includes(currency)
  return (
    <div role="radiogroup" aria-label={q.currencies} className="flex gap-1.5">
      {main.map((c) => (
        <label key={c} className={chipClass(currency === c)}>
          <input type="radio" name={name} className="sr-only" checked={currency === c} onChange={() => pick(c)} />
          {c}
        </label>
      ))}
      <select
        aria-label={q.otherCurrency}
        value={isOther ? currency : ''}
        onChange={(e) => e.target.value && pick(e.target.value)}
        className={cn(chipClass(isOther), 'w-[84px] cursor-pointer pr-7 pl-3 pointer-coarse:text-[16px]')}
      >
        <option value="">{q.otherCurrencyNone}</option>
        {others.map((c) => (
          <option key={c} value={c}>
            {c}
          </option>
        ))}
      </select>
    </div>
  )
}

interface PeopleProps {
  form: Form
  people: Member[]
  me: string
}

/** 谁付的: one avatar. A second payer is in 更多. */
export function PayerRow({ form, people, me }: PeopleProps) {
  const name = useId()
  const payer = useWatch({ control: form.control, name: 'payer' })
  const mode = useWatch({ control: form.control, name: 'mode' })
  if (mode === 'personal') return <p className="m-0 text-secondary text-ink-2">{t.personalPayer}</p>
  return (
    <PeoplePicker
      legend={q.payers}
      type="radio"
      name={name}
      people={people}
      me={me}
      isChecked={(id) => id === payer}
      onToggle={(id) => form.setValue('payer', id, { shouldDirty: true })}
    />
  )
}

/**
 * 谁分: everyone ticked = 平分 among all; untick someone and it becomes 只算
 * 一部分人. Shares, exact amounts and 只是我自己的 are set in 更多.
 */
export function SharersRow({ form, people, me, book }: PeopleProps & { book: MoneyBook }) {
  const name = useId()
  const v = useWatch({ control: form.control }) as ExpenseFormValues
  const error = form.formState.errors.subset as { message?: string; root?: { message?: string } } | undefined
  if (v.mode !== 'equal' && v.mode !== 'subset') {
    return (
      <p className="m-0 text-secondary text-ink-2">
        {v.mode === 'personal' ? t.personalHint : q.splitElsewhere(t.modes[v.mode])}
      </p>
    )
  }
  const chosen = v.mode === 'equal' ? people.map((m) => m.id) : v.subset
  const toggle = (id: string) => {
    const next = chosen.includes(id) ? chosen.filter((x) => x !== id) : [...chosen, id]
    const all = people.every((m) => next.includes(m.id))
    form.setValue('mode', all ? 'equal' : 'subset', { shouldDirty: true })
    form.setValue(
      'subset',
      people.map((m) => m.id).filter((x) => next.includes(x)),
      { shouldDirty: true, shouldValidate: form.formState.isSubmitted },
    )
  }
  return (
    <div className="flex flex-col gap-1">
      <PeoplePicker
        legend={q.sharers}
        type="checkbox"
        name={name}
        people={people}
        me={me}
        isChecked={(id) => chosen.includes(id)}
        onToggle={toggle}
        error={error?.root?.message ?? error?.message}
      />
      <EqualPreview form={form} n={chosen.length} book={book} />
    </div>
  )
}

/** 类别: a row of chips, not a menu. */
export function CategoryChips({ form }: { form: Form }) {
  const name = useId()
  const category = useWatch({ control: form.control, name: 'category' })
  return (
    <fieldset className="m-0 flex min-w-0 flex-col gap-1 border-0 p-0">
      <legend className="mb-1 p-0 text-secondary font-medium text-ink-2">{t.category}</legend>
      <div className="-mx-1 flex gap-1.5 overflow-x-auto px-1 py-0.5 [scrollbar-width:none]">
        {CATEGORIES.map((c) => (
          <label key={c} className={chipClass(category === c)}>
            <input
              type="radio"
              name={name}
              className="sr-only"
              checked={category === c}
              onChange={() => form.setValue('category', c, { shouldDirty: true })}
            />
            {copy.ledger.categories[c]}
          </label>
        ))}
      </div>
    </fieldset>
  )
}

/** 说明: may stay empty; the list then shows the category's name. `aside` sits to its right (拍小票). */
export function DescriptionField({ form, aside, note }: { form: Form; aside?: ReactNode; note?: string | null }) {
  const id = useId()
  const errorId = `${id}-error`
  const category = useWatch({ control: form.control, name: 'category' })
  const error = form.formState.errors.description?.message
  const placeholder = q.descriptionPlaceholder(copy.ledger.categories[category || 'other'] ?? '')
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-secondary font-medium text-ink-2">
        {t.description}
      </label>
      <div className="flex items-center gap-2">
        <input
          id={id}
          autoComplete="off"
          enterKeyHint="done"
          placeholder={placeholder}
          aria-invalid={Boolean(error)}
          aria-describedby={error ? errorId : undefined}
          className="min-h-target w-full min-w-0 flex-1 rounded-control border border-line-strong bg-surface px-3 text-body text-ink placeholder:text-ink-3 pointer-coarse:text-[16px] aria-[invalid=true]:border-payable"
          {...form.register('description')}
        />
        {aside}
      </div>
      {error && (
        <p id={errorId} role="alert" className="m-0 text-secondary text-payable">
          {error}
        </p>
      )}
      {note && (
        <p role="alert" className="m-0 text-secondary text-payable">
          {note}
        </p>
      )}
    </div>
  )
}
