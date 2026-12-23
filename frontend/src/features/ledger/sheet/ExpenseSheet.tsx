import { zodResolver } from '@hookform/resolvers/zod'
import { useEffect, useId, useRef, useState } from 'react'
import { useForm, type FieldErrors } from 'react-hook-form'
import type { ExpenseFields, ExpenseWriteResult } from '@/api/expenses'
import type { Attachment, Book, Expense, Member } from '@/api/types'
import { BottomSheet, ConflictNotice, useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { offlineMore } from '@/copy/offlineMore'
import { Attachments, AuthImage } from '@/features/attachments'
import { discardQueued } from '@/features/outbox/ops'
import { receiptFits } from '@/features/outbox/queue'
import { QueuedView } from '@/features/outbox/QueuedView'
import { formatMoney, minorToDecimalString } from '@/lib/money'
import { todayIn } from '@/lib/time'
import {
  blankValues,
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
import type { ExpenseActions, Here } from '../useExpenseActions'
import { holdKeyboard, releaseKeyboard } from './keyboard'
import { readLastCategory, rememberCategory } from './lastCategory'
import { MORE_FIELDS, usesMore } from './more'
import { MoreSection } from './MoreSection'
import { AmountField, CategoryChips, DescriptionField, PayerRow, SharersRow } from './QuickFields'
import { ReceiptPicker } from './ReceiptPicker'
import { SavedView } from './SavedView'
import { doneSending, sentFrom, startSending, timesRecorded, type Source } from './sending'
import { SheetFooter } from './SheetFooter'
import { useReceiptUpload } from './useReceiptUpload'

const t = copy.ledger.sheet

export type SheetTarget =
  | {
      kind: 'create'
      prefill?: ExpensePrefill
      /** Milestone 4: recording from a 待整理 picture — shown above the form (product design §8.2). */
      fromAttachment?: Attachment
      /** Milestone 4: after the expense is created, e.g. to file that picture onto it. Settles once that is done. */
      onCreated?: (res: ExpenseWriteResult) => Promise<void>
      /** 改一改 on an unsent expense (features/outbox): starts from it, and replaces it once recorded. */
      fromQueued?: { key: string; body: ExpenseFields }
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

/** An unsent expense, shaped like a stored one so the form can start from it. */
function asExpense(key: string, body: ExpenseFields, bookId: string): Expense {
  const tr = body.tax_refund
  return {
    ...body,
    id: key,
    book_id: bookId,
    version: 0,
    created_at: '',
    updated_at: '',
    updated_by_member_id: '',
    tax_refund: tr ? { ...tr, hints: [] } : null,
    effective: null,
    attachment_ids: [],
  } as Expense
}

function initialValues(target: SheetTarget, ctx: FormContext, bookId: string): ExpenseFormValues {
  if (target.kind === 'edit') return expenseValues(target.expense, ctx)
  if (target.fromQueued) return expenseValues(asExpense(target.fromQueued.key, target.fromQueued.body, bookId), ctx)
  const category = target.prefill?.category ?? readLastCategory(bookId)
  return blankValues(ctx, { ...target.prefill, category })
}

/** 再记一笔: amount and description go; who paid, who shares, the category, currency and day stay. */
function nextValues(v: ExpenseFormValues, ctx: FormContext): ExpenseFormValues {
  const blank = blankValues(ctx)
  return {
    ...blank,
    currency: v.currency,
    payer: v.payer,
    date: v.date,
    category: v.category,
    mode: v.mode,
    subset: v.subset,
    shares: v.shares,
  }
}

/** A plain 记一笔 stays open after saving (已记下, 撤回, 再记一笔); one started from somewhere else closes. */
function staysOpen(target: SheetTarget): boolean {
  return (
    target.kind === 'create' && !target.prefill && !target.fromAttachment && !target.onCreated && !target.fromQueued
  )
}

/** After 改一改 on an unsent expense was recorded (sent or queued again): the old one goes. */
function replaceQueued(target: SheetTarget): void {
  if (target.kind === 'create' && target.fromQueued) void discardQueued(target.fromQueued.key)
}

/** What this expense is recorded from, when recording it twice by mistake is possible (./sending). */
function sourceOf(target: SheetTarget): Source | null {
  if (target.kind === 'edit') return null
  const once = target.fromQueued?.key ?? target.fromAttachment?.id
  if (once) return { key: once, once: true }
  return target.prefill?.item_id ? { key: target.prefill.item_id, once: false } : null
}

/**
 * 记一笔 / 改这笔账, built for one hand at the till (product design §6.1):
 * the amount has the focus and the biggest type, the defaults (paid by me,
 * everyone 平分, today, the last category) need no taps, and the rest waits
 * under 更多. The same sheet serves the 账本, 退税, an itinerary item and a booking.
 */
export function ExpenseSheet({ book, members, target, actions, onClose }: Props) {
  const formId = useId()
  const toast = useUndoToast()
  const amountRef = useRef<HTMLInputElement>(null)
  const editing = target.kind === 'edit' ? target.expense : null
  const ctx = contextOf(book, members, editing)
  const people = [...activeInOrder(members), ...pastIn(editing, members)]
  const readOnly = book.archived
  const [expense, setExpense] = useState<Expense | null>(editing)
  const [initial, setInitial] = useState(() => initialValues(target, ctx, book.id))
  const form = useForm<ExpenseFormValues>({ resolver: zodResolver(expenseSchema), defaultValues: initial })
  const [more, setMore] = useState(
    () => usesMore(initial) || (target.kind === 'create' && Boolean(target.prefill?.taxRefund)),
  )
  const [estimateTouched, setEstimateTouched] = useState(() => {
    const c = computedRefund(initial)
    return (
      target.kind === 'edit' &&
      Boolean(initial.trEstimate) &&
      (!c || initial.trEstimate !== minorToDecimalString(c.amount, c.currency))
    )
  })
  const [noChange, setNoChange] = useState(false)
  const [invalid, setInvalid] = useState(false)
  const [twice, setTwice] = useState(false)
  const source = sourceOf(target)
  const [times, setTimes] = useState(() => timesRecorded(source))
  const [receipt, setReceipt] = useState<File | null>(null)
  const [receiptProblem, setReceiptProblem] = useState<string | null>(null)
  const upload = useReceiptUpload(book.id)
  const [saved, setSaved] = useState<{ res: ExpenseWriteResult; values: ExpenseFormValues; file: File | null } | null>(
    null,
  )
  // Kept in the outbox for later (no network): what was recorded, to show and to take back.
  const [queued, setQueued] = useState<{
    key: string
    body: ExpenseFields
    values: ExpenseFormValues
    file: File | null
  } | null>(null)

  // A new expense starts on the amount (also after 再记一笔 and 撤回); then the
  // stand-in that held the keyboard up can go.
  const creating = target.kind === 'create' && !readOnly
  const done = Boolean(saved || queued)
  useEffect(() => {
    if (!done && creating) amountRef.current?.focus()
    releaseKeyboard()
  }, [done, creating])

  const link = {
    item_id: expense?.item_id ?? (target.kind === 'create' ? (target.prefill?.item_id ?? null) : null),
    booking_id: expense?.booking_id ?? (target.kind === 'create' ? (target.prefill?.booking_id ?? null) : null),
  }

  const toastCreated = (res: ExpenseWriteResult) =>
    toast.show({ message: t.toast.create, onUndo: actions.undo(res.changeSetId) })

  const afterCreate = async (res: ExpenseWriteResult, values: ExpenseFormValues, file: File | null, here: Here) => {
    rememberCategory(book.id, values.category)
    replaceQueued(target)
    const problem = file && res.expense ? await upload.run(file, res.expense.id, res.changeSetId) : null
    if (here() && (staysOpen(target) || problem)) return setSaved({ res, values, file })
    if (problem) toast.show({ message: t.saved.receiptFailed(problem), onUndo: actions.undo(res.changeSetId) })
    else toastCreated(res)
    const filed = target.kind === 'create' ? target.onCreated?.(res) : undefined
    if (here()) onClose()
    await filed
  }

  const create = (values: ExpenseFormValues, body: ExpenseFields) => {
    const file = receipt
    if (source && !startSending(source, times)) return setTwice(true)
    const settled = () => source && doneSending(source)
    actions.run(
      { kind: 'create', body },
      {
        quiet: true,
        receipt: file,
        onDone: (res, here) => {
          if (source) sentFrom(source)
          if (!source?.once) settled()
          // The picture is still in 待整理 until it is filed.
          void afterCreate(res, values, file, here).finally(() => source?.once && settled())
        },
        onFailed: settled,
        onQueued: (key, here) => {
          if (source) sentFrom(source)
          settled()
          rememberCategory(book.id, values.category)
          replaceQueued(target)
          if (!here()) toast.show({ message: offlineMore.outbox.queuedTitle })
          else if (staysOpen(target)) setQueued({ key, body, values, file })
          else onClose()
        },
      },
    )
  }
  const closeAfter = (_: ExpenseWriteResult, here: Here) => {
    if (here()) onClose()
  }

  const onInvalid = (errors: FieldErrors<ExpenseFormValues>) => {
    setInvalid(true)
    if (MORE_FIELDS.some((k) => k in errors)) setMore(true)
  }

  /**
   * `on`: the expense stored now, as I saw it: the one the form was filled from, or theirs after a conflict.
   * Read from the form each time, so what I typed after a conflict goes too.
   */
  const save = (on: Expense | null) =>
    form.handleSubmit((values) => {
      setNoChange(false)
      setInvalid(false)
      setTwice(false)
      if (actions.busy || upload.state === 'uploading') return
      const fields = toFields(values, ctx, link, expense)
      if (!expense || !on) return create(values, fields)
      // 算谁的 not touched: keep the stored split and do not send it (B10).
      const patch = editPatch(expense, fields, !splitTouched(initial, values), on)
      if (Object.keys(patch).length > 0)
        return actions.run({ kind: 'edit', expense: on, patch }, { onDone: closeAfter })
      if (on === expense) return setNoChange(true)
      actions.useTheirs(on)
      toast.show({ message: t.noChange })
      onClose()
    }, onInvalid)()

  const pickTheirs = (theirs: Expense) => {
    actions.useTheirs(theirs)
    setExpense(theirs)
    const values = expenseValues(theirs, contextOf(book, members, theirs))
    setInitial(values)
    form.reset(values)
  }
  const remove = (on: Expense) => actions.run({ kind: 'delete', expense: on }, { onDone: closeAfter })

  const again = () => {
    const last = saved ?? queued
    if (!last) return
    setTimes(timesRecorded(source))
    holdKeyboard()
    form.reset(nextValues(last.values, ctx))
    setReceipt(null)
    setReceiptProblem(null)
    upload.reset()
    setSaved(null)
    setQueued(null)
  }
  const undoQueued = () => {
    if (!queued) return
    void discardQueued(queued.key).then((gone) => {
      if (!gone) return
      holdKeyboard()
      form.reset(queued.values)
      setReceipt(queued.file)
      setQueued(null)
    })
  }
  const undo = () => {
    if (!saved) return
    setTimes(timesRecorded(source))
    holdKeyboard()
    actions.undo(saved.res.changeSetId)?.()
    form.reset(saved.values)
    setReceipt(saved.file)
    upload.reset()
    setSaved(null)
  }
  const finish = () => {
    if (saved) toastCreated(saved.res)
    onClose()
  }

  const refused = source?.once ? t.alreadySent : t.stillSending
  const problem = twice ? refused : invalid ? t.quick.fixErrors : null
  const conflict = actions.conflict
  const title = readOnly ? t.viewTitle : expense ? t.editTitle : t.addTitle
  const footer = readOnly ? undefined : (
    <SheetFooter
      formId={formId}
      editing={expense}
      saved={done}
      busy={actions.busy || upload.state === 'uploading'}
      error={done ? null : (actions.error ?? problem)}
      onAgain={again}
      onFinish={finish}
      onDelete={() => expense && remove(expense)}
    />
  )

  if (saved?.res.expense) {
    return (
      <BottomSheet open onClose={finish} title={title} footer={footer}>
        <SavedView
          expense={saved.res.expense}
          book={book}
          receipt={upload.state}
          onUndo={undo}
          onRetryReceipt={() =>
            saved.file && saved.res.expense && void upload.run(saved.file, saved.res.expense.id, saved.res.changeSetId)
          }
        />
      </BottomSheet>
    )
  }

  if (queued) {
    return (
      <BottomSheet open onClose={finish} title={title} footer={footer}>
        <QueuedView
          body={queued.body}
          book={book}
          receipt={!queued.file ? 'none' : receiptFits(queued.file) ? 'kept' : 'too-big'}
          onUndo={undoQueued}
        />
      </BottomSheet>
    )
  }

  return (
    <BottomSheet open onClose={onClose} title={title} footer={footer} initialFocus={creating ? amountRef : undefined}>
      <div className="flex flex-col gap-4">
        {readOnly && <p className="m-0 text-secondary text-ink-3">{t.readOnly}</p>}
        {target.kind === 'create' && target.fromAttachment && (
          <AuthImage
            bookId={book.id}
            url={target.fromAttachment.urls.content}
            alt={target.fromAttachment.filename}
            className="h-48 w-full rounded-control bg-muted object-contain"
            skeletonClassName="h-32"
          />
        )}
        {conflict && (
          <ConflictNotice
            by={nameOf(conflict.theirs.updated_by_member_id, book.me, members)}
            theirs={t.theirs(
              formatMoney(conflict.theirs.amount, book),
              conflict.theirs.description ?? copy.ledger.categories[conflict.theirs.category] ?? '',
            )}
            onUseTheirs={() => pickTheirs(conflict.theirs)}
            onUseMine={() => (conflict.kind === 'delete' ? remove(conflict.theirs) : void save(conflict.theirs))}
            mineLabel={conflict.kind === 'delete' ? t.deleteAnyway : copy.error.useMine}
            busy={actions.busy}
          />
        )}
        {noChange && (
          <p role="status" className="m-0 text-secondary text-ink-2">
            {t.noChange}
          </p>
        )}
        <form
          id={formId}
          noValidate
          onSubmit={(e) => {
            e.preventDefault()
            void save(expense)
          }}
        >
          <fieldset disabled={readOnly} className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
            <AmountField form={form} book={book} amountRef={amountRef} />
            <PayerRow form={form} people={people} me={book.me} />
            <SharersRow form={form} people={people} me={book.me} book={book} />
            <CategoryChips form={form} />
            <DescriptionField
              form={form}
              note={receiptProblem}
              aside={
                !expense &&
                !readOnly &&
                !(target.kind === 'create' && target.fromAttachment) && (
                  <ReceiptPicker file={receipt} onFile={setReceipt} onProblem={setReceiptProblem} />
                )
              }
            />
            <MoreSection
              form={form}
              people={people}
              book={book}
              open={more}
              onToggle={() => setMore((x) => !x)}
              today={ctx.today}
              linked={Boolean(link.item_id || link.booking_id)}
              visibility={expense ? (expense.split.mode === 'personal' ? 'personal' : 'shared') : null}
              estimateTouched={estimateTouched}
              onEstimateTouched={setEstimateTouched}
            />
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
