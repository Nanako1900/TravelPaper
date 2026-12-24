import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { isApiError } from '@/api/errors'
import { useRates, useRateWrite } from '@/api/ledger'
import type { Book, Member, Rate } from '@/api/types'
import { BottomSheet, Button, ConflictNotice, Field, FormFields, inputClass, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { isPositiveDecimal } from '@/features/ledger/engine'
import { nameOf } from '@/features/ledger/people'
import { errorText, isConflict } from '@/lib/errors'

const t = copy.ledger.rates

const schema = z.object({
  rate: z
    .string()
    .trim()
    .refine((s) => /^\d{1,9}(\.\d{1,10})?$/.test(s) && isPositiveDecimal(s), t.invalid),
})
type Values = z.infer<typeof schema>

interface Props {
  book: Book
  members: Member[]
  currency: string
  current: Rate | null
  /** From the section, which outlives this sheet. */
  undo: (changeSetId: string | null) => (() => void) | undefined
  onClose: () => void
}

/**
 * Someone agreed a rate for this currency while I was agreeing one too (my PUT
 * had no `If-Match`): 409 version_conflict with `details.current`, the rate that
 * won (openapi setRate, 0.7.0). Without `current`, read the rate that exists now.
 */
function firstTimeRace(err: unknown, on: Rate | null): boolean {
  return on === null && isConflict(err)
}

/** Agree on or change one currency's rate; `If-Match` when it exists. The whole book is recalculated. */
export function RateSheet({ book, members, currency, current, undo, onClose }: Props) {
  const formId = useId()
  const toast = useUndoToast()
  const write = useRateWrite(book.id)
  const table = useRates(book.id)
  const [base, setBase] = useState<Rate | null>(current)
  const [theirs, setTheirs] = useState<Rate | null>(null)
  const [error, setError] = useState<string | null>(null)
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { rate: current?.rate ?? '' } })

  const send = (rate: string, on: Rate | null) => {
    setError(null)
    setTheirs(null)
    write.mutate(
      { currency, rate, current: on },
      {
        onSuccess: ({ changeSetId }) => {
          toast.show({ message: t.toast, onUndo: undo(changeSetId) })
          onClose()
        },
        onError: (err) => {
          const cur = isApiError(err) ? (err.details.current as Rate | undefined) : undefined
          if (isConflict(err) && cur) return setTheirs(cur)
          if (!firstTimeRace(err, on)) return setError(errorText(err))
          // A conflict without `current`: read the rate that now exists.
          void table.refetch().then((r) => {
            const now = r.data?.rates.find((x) => x.currency === currency)
            if (now) setTheirs(now)
            else setError(errorText(err))
          })
        },
      },
    )
  }
  const submit = form.handleSubmit((v) => send(v.rate.trim(), base))
  const useTheirs = () => {
    if (!theirs) return
    setBase(theirs)
    form.reset({ rate: theirs.rate })
    setTheirs(null)
  }

  return (
    <BottomSheet
      open
      onClose={onClose}
      title={t.sheetTitle(currency)}
      footer={
        <Button type="submit" form={formId} variant="primary" block disabled={write.isPending}>
          {t.save}
        </Button>
      }
    >
      <div className="flex flex-col gap-3">
        {theirs && (
          <ConflictNotice
            by={nameOf(theirs.updated_by_member_id, book.me, members)}
            theirs={t.line(currency, theirs.rate, book.settle_currency)}
            onUseTheirs={useTheirs}
            onUseMine={() => send(form.getValues('rate').trim(), theirs)}
            busy={write.isPending}
          />
        )}
        {error && (
          <p role="alert" className="m-0 text-secondary text-payable">
            {error}
          </p>
        )}
        <form id={formId} noValidate onSubmit={(e) => void submit(e)}>
          <FormFields saving={write.isPending}>
            <Field
              label={t.field(currency, book.settle_currency)}
              hint={t.hint}
              error={form.formState.errors.rate?.message}
            >
              {(f) => (
                <input
                  {...f}
                  inputMode="decimal"
                  autoComplete="off"
                  className={inputClass}
                  {...form.register('rate')}
                />
              )}
            </Field>
          </FormFields>
        </form>
      </div>
    </BottomSheet>
  )
}
