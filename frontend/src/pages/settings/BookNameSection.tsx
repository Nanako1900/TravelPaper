import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import type { Book } from '@/api/types'
import { Button, ConflictNotice, Field, FormFields, inputClass, SectionHeading } from '@/components/ui'
import { copy } from '@/copy'
import { nameOf } from '@/features/ledger/people'
import type { Member } from '@/api/types'
import type { SettingsActions } from './useSettingsActions'
import { pointCount } from '@/lib/names'

const t = copy.settings.name
const KEY = 'book-name'

// openapi Title: 1–80 code points.
const schema = z.object({
  title: z
    .string()
    .trim()
    .min(1, t.required)
    .refine((s) => pointCount(s) <= 80, t.tooLong),
})
type Values = z.infer<typeof schema>

/** 书名: rename the book (PATCH with If-Match), with undo and the conflict notice. */
export function BookNameSection({
  book,
  members,
  actions,
}: {
  book: Book
  members: Member[]
  actions: SettingsActions
}) {
  const form = useForm<Values>({ resolver: zodResolver(schema), values: { title: book.title } })
  const conflict = actions.conflict?.key === KEY ? actions.conflict : null
  const submit = form.handleSubmit(({ title }) => {
    if (title === book.title) return
    actions.run({ kind: 'rename-book', book, title }, { key: KEY, done: t.saved, undoable: true })
  })
  return (
    <section aria-labelledby="name-h" className="flex flex-col gap-3 px-page pt-6">
      <SectionHeading id="name-h">{t.heading}</SectionHeading>
      <form
        noValidate
        onSubmit={(e) => void submit(e)}
        className="flex flex-col gap-3 rounded-card border border-line bg-surface p-card"
      >
        <FormFields saving={actions.pendingKey === KEY} disabled={book.archived}>
          <Field label={t.label} error={form.formState.errors.title?.message}>
            {(f) => <input {...f} className={inputClass} {...form.register('title')} />}
          </Field>
        </FormFields>
        {!book.archived && (
          <Button type="submit" className="self-start" busy={actions.pendingKey === KEY}>
            {t.save}
          </Button>
        )}
        {conflict && 'title' in conflict.current && (
          <ConflictNotice
            by={nameOf(conflict.current.updated_by_member_id, book.me, members)}
            theirs={copy.settings.theirsName(conflict.current.title)}
            onUseTheirs={actions.useTheirs}
            onUseMine={actions.useMine}
            busy={actions.busy}
          />
        )}
      </form>
    </section>
  )
}
