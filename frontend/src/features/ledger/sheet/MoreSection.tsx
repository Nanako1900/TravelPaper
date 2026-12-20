import { useId } from 'react'
import { useWatch, type UseFormReturn } from 'react-hook-form'
import type { Book, Member } from '@/api/types'
import { Button, DateInput, Field, Switch } from '@/components/ui'
import { copy } from '@/copy'
import { minorToDecimalString } from '@/lib/money'
import { formatMonthDay } from '@/lib/time'
import { computedRefund, type ExpenseFormValues } from '../expenseForm'
import { MoreFields } from './MoreFields'
import { SplitFields } from './SplitFields'
import { TaxRefundFields } from './TaxRefundFields'

const t = copy.ledger.sheet
const q = t.quick

type Form = UseFormReturn<ExpenseFormValues>

interface Props {
  form: Form
  people: Member[]
  book: Book
  open: boolean
  onToggle: () => void
  today: string
  linked: boolean
  visibility: 'personal' | 'shared' | null
  estimateTouched: boolean
  onEstimateTouched: (touched: boolean) => void
}

/**
 * 更多, folded by default: how to split beyond 平分, a second payer, 实际扣款,
 * 退税, the date and what the expense is linked to (product design §6.2–§6.8).
 */
export function MoreSection(props: Props) {
  const { form, open, onToggle, today } = props
  const panelId = useId()
  const date = useWatch({ control: form.control, name: 'date' })
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col">
        <Button variant="link" aria-expanded={open} aria-controls={panelId} onClick={onToggle} className="self-start">
          {open ? t.less : t.more}
        </Button>
        {!open && (
          <p className="m-0 text-label text-ink-3">
            {date && date !== today ? `${q.moreDate(formatMonthDay(date))} · ${q.moreSummary}` : q.moreSummary}
          </p>
        )}
      </div>
      <div id={panelId} hidden={!open} className="flex flex-col gap-4">
        {open && <MoreBody {...props} />}
      </div>
    </div>
  )
}

function MoreBody({ form, people, book, linked, visibility, estimateTouched, onEstimateTouched }: Props) {
  const [taxRefundOn, date] = useWatch({ control: form.control, name: ['taxRefund', 'date'] })
  return (
    <>
      <SplitFields form={form} people={people} me={book.me} book={book} visibility={visibility} />
      <MoreFields form={form} people={people} me={book.me} book={book} />
      <Field label={t.date} hint={q.dateHint} error={form.formState.errors.date?.message}>
        {(f) => <DateInput {...f} value={date} {...form.register('date')} />}
      </Field>
      <TaxRefundToggle form={form} />
      {taxRefundOn && (
        <TaxRefundFields
          form={form}
          people={people}
          me={book.me}
          book={book}
          estimateTouched={estimateTouched}
          onEstimateTouched={onEstimateTouched}
        />
      )}
      {linked && <p className="m-0 text-secondary text-ink-3">{q.linked}</p>}
    </>
  )
}

/** Turning 退税 on starts from what is already typed: the price, the day, the payer's passport. */
function TaxRefundToggle({ form }: { form: Form }) {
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
