import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useWatch, useForm, type UseFormReturn } from 'react-hook-form'
import { useRates } from '@/api/ledger'
import type { ExpenseWriteResult } from '@/api/expenses'
import type { Attachment, Book, Expense, Member } from '@/api/types'
import { BottomSheet, Button, ConflictNotice, Field, inputClass, Switch } from '@/components/ui'
import { copy } from '@/copy'
import { Attachments, AuthImage } from '@/features/attachments'
import { formatMoney, minorToDecimalString } from '@/lib/money'
import { todayIn } from '@/lib/time'
import {
  blankValues,
  CATEGORIES,
  computedRefund,
  editPatch,
  expenseSchema,
  expenseValues,
  splitTouched,
  toFields,
  type ExpenseFormValues,
  type ExpensePrefill,
  type FormContext,
} from '../expenseForm'
import { activeInOrder, nameOf } from '../people'
import type { ExpenseActions } from '../useExpenseActions'
import { MoreFields } from './MoreFields'
import { SplitFields } from './SplitFields'
import { TaxRefundFields } from './TaxRefundFields'

const t = copy.ledger.sheet

/**
 * ASSUMPTION: besides the book's two currencies and those with a rate, a few
 * common ones to pick from; an expense in one without a rate is recorded and
 * shown as not convertible until someone agrees a rate.
 */
const OTHER_CURRENCIES = ['USD', 'EUR', 'GBP', 'HKD', 'KRW', 'TWD', 'SGD', 'THB']

export type SheetTarget =
  | {
      kind: 'create'
      prefill?: ExpensePrefill
      /** Milestone 4: recording from a 待整理 picture — shown above the form (product design §8.2). */
      fromAttachment?: Attachment
      /** Milestone 4: after the expense is created, e.g. to file that picture onto it. */
      onCreated?: (res: ExpenseWriteResult) => void
    }
  | { kind: 'edit'; expense: Expense }

interface Props {
  book: Book
  members: Member[]
  target: SheetTarget
  actions: ExpenseActions
  onClose: () => void
}

/** Who left but is still in this expense (split or payers): kept in the form so their part stays. */
function pastIn(expense: Expense | null, members: Member[]): Member[] {
  if (!expense) return []
  const ids = new Set([...expense.split.parts.map((p) => p.member_id), ...expense.payers.map((p) => p.member_id)])
  return members.filter((m) => m.status !== 'active' && ids.has(m.id)).sort((a, b) => a.order - b.order)
}

function contextOf(book: Book, members: Member[], expense: Expense | null): FormContext {
  return {
    me: book.me,
    people: [...activeInOrder(members), ...pastIn(expense, members)].map((m) => m.id),
    localCurrency: book.local_currency,
    settleCurrency: book.settle_currency,
    today: todayIn(book.timezone),
  }
}

function initialValues(target: SheetTarget, ctx: FormContext): ExpenseFormValues {
  return target.kind === 'edit' ? expenseValues(target.expense, ctx) : blankValues(ctx, target.prefill)
}

/**
 * 记一笔 / 改这笔账: only the amount is required (product design §6.1). The
 * same sheet serves the 账本, 退税, an itinerary item and a booking.
 */
export function ExpenseSheet({ book, members, target, actions, onClose }: Props) {
  const formId = useId()
  const editing = target.kind === 'edit' ? target.expense : null
  const ctx = contextOf(book, members, editing)
  const people = [...activeInOrder(members), ...pastIn(editing, members)]
  const readOnly = book.archived
  const [expense, setExpense] = useState<Expense | null>(target.kind === 'edit' ? target.expense : null)
  const [initial, setInitial] = useState(() => initialValues(target, ctx))
  const form = useForm<ExpenseFormValues>({
    resolver: zodResolver(expenseSchema),
    defaultValues: initial,
  })
  const [more, setMore] = useState(() => {
    const v = form.getValues()
    return Boolean(v.secondPayer || v.charged)
  })
  const [estimateTouched, setEstimateTouched] = useState(() => {
    const v = form.getValues()
    const c = computedRefund(v)
    return (
      target.kind === 'edit' &&
      Boolean(v.trEstimate) &&
      (!c || v.trEstimate !== minorToDecimalString(c.amount, c.currency))
    )
  })
  const [noChange, setNoChange] = useState(false)
  const taxRefundOn = useWatch({ control: form.control, name: 'taxRefund' })

  const link = {
    item_id: expense?.item_id ?? (target.kind === 'create' ? (target.prefill?.item_id ?? null) : null),
    booking_id: expense?.booking_id ?? (target.kind === 'create' ? (target.prefill?.booking_id ?? null) : null),
  }

  const submit = form.handleSubmit((values) => {
    setNoChange(false)
    const fields = toFields(values, ctx, link, expense)
    if (!expense) {
      const onCreated = target.kind === 'create' ? target.onCreated : undefined
      const onDone = (res: ExpenseWriteResult) => {
        onCreated?.(res)
        onClose()
      }
      return actions.run({ kind: 'create', body: fields }, { onDone })
    }
    // 算谁的 not touched: keep the stored split and do not send it (B10).
    const patch = editPatch(expense, fields, !splitTouched(initial, values))
    if (Object.keys(patch).length === 0) return setNoChange(true)
    actions.run({ kind: 'edit', expense, patch }, { onDone: onClose })
  })

  const pickTheirs = () => {
    const theirs = actions.useTheirs()
    if (!theirs) return
    setExpense(theirs)
    const values = expenseValues(theirs, contextOf(book, members, theirs))
    setInitial(values)
    form.reset(values)
  }

  const title = readOnly ? t.viewTitle : expense ? t.editTitle : t.addTitle
  const footer = readOnly ? undefined : (
    <div className="flex gap-2">
      <Button type="submit" form={formId} variant="primary" className="flex-1" disabled={actions.busy}>
        {expense ? t.save : t.add}
      </Button>
      {expense && (
        <Button
          className="text-removed"
          disabled={actions.busy}
          onClick={() => actions.run({ kind: 'delete', expense }, { onDone: onClose })}
        >
          {t.delete}
        </Button>
      )}
    </div>
  )

  return (
    <BottomSheet open onClose={onClose} title={title} footer={footer}>
      <div className="flex flex-col gap-4">
        {readOnly && <p className="m-0 text-secondary text-ink-3">{t.readOnly}</p>}
        {target.kind === 'create' && target.fromAttachment && (
          <AuthImage
            bookId={book.id}
            url={target.fromAttachment.urls.content}
            alt={target.fromAttachment.filename}
            className="max-h-72 w-full rounded-control bg-muted object-contain"
            skeletonClassName="h-48"
          />
        )}
        {actions.conflict && (
          <ConflictNotice
            by={nameOf(actions.conflict.theirs.updated_by_member_id, book.me, members)}
            theirs={t.theirs(
              formatMoney(actions.conflict.theirs.amount, book),
              actions.conflict.theirs.description ?? copy.ledger.list.noDescription,
            )}
            onUseTheirs={pickTheirs}
            onUseMine={() => actions.useMine({ onDone: onClose })}
            mineLabel={actions.conflict.kind === 'delete' ? t.deleteAnyway : copy.error.useMine}
            busy={actions.busy}
          />
        )}
        {actions.error && (
          <p role="alert" className="m-0 text-secondary text-payable">
            {actions.error}
          </p>
        )}
        {noChange && (
          <p role="status" className="m-0 text-secondary text-ink-2">
            {t.noChange}
          </p>
        )}
        <form id={formId} noValidate onSubmit={(e) => void submit(e)}>
          <fieldset disabled={readOnly} className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
            <MainFields form={form} people={people} book={book} />
            <SplitFields
              form={form}
              people={people}
              me={book.me}
              book={book}
              visibility={expense ? (expense.split.mode === 'personal' ? 'personal' : 'shared') : null}
            />
            <DateAndCategory form={form} />
            <TaxRefundToggle form={form} />
            {taxRefundOn && (
              <TaxRefundFields
                form={form}
                people={people}
                me={book.me}
                book={book}
                estimateTouched={estimateTouched}
                onEstimateTouched={setEstimateTouched}
              />
            )}
            <Button variant="link" aria-expanded={more} onClick={() => setMore((x) => !x)} className="self-start">
              {more ? t.less : t.more}
            </Button>
            {more && <MoreFields form={form} people={people} me={book.me} book={book} />}
          </fieldset>
        </form>
        {expense && (
          <Attachments
            target={{ type: 'expense', id: expense.id }}
            attachmentIds={expense.attachment_ids}
            readOnly={readOnly}
            personal={expense.split.mode === 'personal'}
          />
        )}
      </div>
    </BottomSheet>
  )
}

interface PartProps {
  form: UseFormReturn<ExpenseFormValues>
}

function MainFields({ form, people, book }: PartProps & { people: Member[]; book: Book }) {
  const { register, formState } = form
  const errors = formState.errors
  const v = useWatch({ control: form.control }) as ExpenseFormValues
  const rates = useRates(book.id)
  const currencies = [
    ...new Set([
      book.local_currency,
      book.settle_currency,
      ...(rates.data?.rates.map((r) => r.currency) ?? []),
      v.currency,
      ...OTHER_CURRENCIES,
    ]),
  ]
  const noRate =
    rates.isSuccess &&
    v.currency !== book.settle_currency &&
    !rates.data.rates.some((r) => r.currency === v.currency) &&
    !v.charged.trim()
  return (
    <>
      <div className="flex gap-2">
        <Field className="flex-1" label={t.amount} error={errors.amount?.message}>
          {(f) => (
            <input {...f} inputMode="decimal" autoComplete="off" className={inputClass} {...register('amount')} />
          )}
        </Field>
        <Field className="w-28" label={t.currency}>
          {(f) => (
            <select {...f} className={inputClass} {...register('currency')}>
              {currencies.map((c) => (
                <option key={c} value={c}>
                  {c}
                </option>
              ))}
            </select>
          )}
        </Field>
      </div>
      {noRate && <p className="m-0 text-secondary text-attention">{t.noRate(v.currency)}</p>}
      <Field label={t.description} hint={t.descriptionHint} error={errors.description?.message}>
        {(f) => <input {...f} autoComplete="off" className={inputClass} {...register('description')} />}
      </Field>
      {v.mode === 'personal' ? (
        <p className="m-0 text-secondary text-ink-2">{t.personalPayer}</p>
      ) : (
        <Field label={t.payer}>
          {(f) => (
            <select {...f} className={inputClass} {...register('payer')}>
              {people.map((m) => (
                <option key={m.id} value={m.id}>
                  {m.id === book.me ? t.payerYou(m.name) : m.name}
                </option>
              ))}
            </select>
          )}
        </Field>
      )}
    </>
  )
}

function DateAndCategory({ form }: PartProps) {
  const { register, formState } = form
  return (
    <div className="flex gap-2">
      <Field className="flex-1" label={t.date} error={formState.errors.date?.message}>
        {(f) => <input {...f} type="date" className={inputClass} {...register('date')} />}
      </Field>
      <Field className="flex-1" label={t.category}>
        {(f) => (
          <select {...f} className={inputClass} {...register('category')}>
            <option value="">{t.categoryNone}</option>
            {CATEGORIES.map((c) => (
              <option key={c} value={c}>
                {copy.ledger.categories[c]}
              </option>
            ))}
          </select>
        )}
      </Field>
    </div>
  )
}

/** Turning 退税 on starts from what is already typed: the price, the day, the payer's passport. */
function TaxRefundToggle({ form }: PartProps) {
  const on = useWatch({ control: form.control, name: 'taxRefund' })
  const toggle = (next: boolean) => {
    const v = form.getValues()
    form.setValue('taxRefund', next)
    if (!next || v.trIncluded.trim()) return
    form.setValue('trIncluded', v.amount)
    form.setValue('trDate', v.date)
    form.setValue('trPassport', v.mode === 'personal' ? form.getValues('payer') : v.payer)
    const est = computedRefund({ ...v, trIncluded: v.amount })
    if (est) form.setValue('trEstimate', minorToDecimalString(est.amount, est.currency))
  }
  return <Switch checked={on} onChange={toggle} label={t.taxRefund} description={t.taxRefundHint} />
}
