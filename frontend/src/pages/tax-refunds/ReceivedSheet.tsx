import { zodResolver } from '@hookform/resolvers/zod'
import { useId } from 'react'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import type { Expense, Money } from '@/api/types'
import { BottomSheet, Button, Field, FormFields, inputClass } from '@/components/ui'
import { taxRefunds as taxRefundsCopy } from '@/copy/taxRefunds'
import { minorToDecimalString, parseMoney } from '@/lib/money'

const t = taxRefundsCopy.received

interface Props {
  expense: Expense
  busy: boolean
  onSubmit: (refunded: Money) => void
  onClose: () => void
}

/** "已到账" asks for the amount that actually arrived (a shop may keep a fee). */
export function ReceivedSheet({ expense, busy, onSubmit, onClose }: Props) {
  const formId = useId()
  const est = expense.tax_refund?.estimated_refund
  const currency = est?.currency ?? expense.amount.currency
  const included = expense.tax_refund?.tax_included.currency === currency ? expense.tax_refund.tax_included : null
  const schema = z.object({
    amount: z
      .string()
      .trim()
      .min(1, t.required)
      .refine((s) => parseMoney(s, currency) !== null, t.invalid)
      // The server refuses more than the tax-included price (openapi TaxRefundInput, 400 tax_refund).
      .refine((s) => !included || (parseMoney(s, currency) ?? 0) <= included.amount, {
        message: included ? t.tooMuch(minorToDecimalString(included.amount, currency), currency) : t.invalid,
      }),
  })
  const form = useForm<{ amount: string }>({
    resolver: zodResolver(schema),
    defaultValues: { amount: est ? minorToDecimalString(est.amount, est.currency) : '' },
  })
  const submit = form.handleSubmit((v) => onSubmit({ amount: parseMoney(v.amount, currency) ?? 0, currency }))
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={t.title}
      footer={
        <Button type="submit" form={formId} variant="primary" block busy={busy}>
          {t.save}
        </Button>
      }
    >
      <form id={formId} noValidate onSubmit={(e) => void submit(e)}>
        <FormFields saving={busy}>
          <Field label={t.field(currency)} hint={t.hint} error={form.formState.errors.amount?.message}>
            {(f) => (
              <input
                {...f}
                inputMode="decimal"
                autoComplete="off"
                className={inputClass}
                {...form.register('amount')}
              />
            )}
          </Field>
        </FormFields>
      </form>
    </BottomSheet>
  )
}
