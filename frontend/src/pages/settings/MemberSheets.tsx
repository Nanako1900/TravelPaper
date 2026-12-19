import { zodResolver } from '@hookform/resolvers/zod'
import { useId } from 'react'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { useBalances } from '@/api/ledger'
import type { Book, Member } from '@/api/types'
import { BottomSheet, Button, Field, inputClass, Skeleton } from '@/components/ui'
import { copy } from '@/copy'
import { formatMoney } from '@/lib/money'

const t = copy.settings.members

export const nameSchema = z.object({ name: z.string().trim().min(1, t.nameRequired).max(20, t.nameTooLong) })
export type NameValues = z.infer<typeof nameSchema>

/** 改名字: a one-field sheet. */
export function RenameSheet({
  member,
  busy,
  onSave,
  onClose,
}: {
  member: Member
  busy: boolean
  onSave: (name: string) => void
  onClose: () => void
}) {
  const formId = useId()
  const form = useForm<NameValues>({ resolver: zodResolver(nameSchema), defaultValues: { name: member.name } })
  const submit = form.handleSubmit(({ name }) => onSave(name))
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={t.renameTitle}
      footer={
        <Button type="submit" form={formId} variant="primary" block disabled={busy}>
          {copy.common.save}
        </Button>
      }
    >
      <form id={formId} noValidate onSubmit={(e) => void submit(e)}>
        <Field label={t.nameLabel} error={form.formState.errors.name?.message}>
          {(f) => <input {...f} className={inputClass} {...form.register('name')} />}
        </Field>
      </form>
    </BottomSheet>
  )
}

/** A yes/no sheet for the irreversible-ish steps: remove, leave, delete. */
export function ConfirmSheet({
  title,
  body,
  confirm,
  busy,
  onConfirm,
  onClose,
  children,
}: {
  title: string
  body: string
  confirm: string
  busy: boolean
  onConfirm: () => void
  onClose: () => void
  children?: React.ReactNode
}) {
  return (
    <BottomSheet
      open
      onClose={onClose}
      title={title}
      footer={
        <div className="flex gap-2">
          <Button block onClick={onClose}>
            {copy.common.cancel}
          </Button>
          <Button block variant="primary" disabled={busy} onClick={onConfirm}>
            {confirm}
          </Button>
        </div>
      }
    >
      <div className="flex flex-col gap-3">
        <p className="m-0 text-body text-ink-2">{body}</p>
        {children}
      </div>
    </BottomSheet>
  )
}

/** Before leaving: say so when my balance is not zero. It warns, it never blocks (product design §4.1). */
export function UnsettledNote({ book }: { book: Book }) {
  const balances = useBalances(book.id)
  if (balances.isPending) return <Skeleton className="h-5 w-48" />
  const net = balances.data?.my_net
  if (!net || net.amount === 0 || balances.data?.settled) return null
  const s = copy.ledger.summary
  const sentence =
    net.amount > 0 ? s.othersOweMe(formatMoney(net, book)) : s.iOwe(formatMoney({ ...net, amount: -net.amount }, book))
  return <p className="m-0 rounded-control bg-attention-soft p-3 text-secondary text-attention">{t.leaveUnsettled(sentence)}</p>
}
