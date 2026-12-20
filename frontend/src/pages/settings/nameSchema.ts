import { z } from 'zod'
import { copy } from '@/copy'
import { nameField } from '@/lib/names'
import { peopleMore } from '@/copy/peopleMore'

const t = copy.settings.members

/** A member's name in this book: 1–20 code points after trimming, no hidden controls (openapi NameInput). */
export const nameSchema = z.object({
  name: nameField({ required: t.nameRequired, tooLong: t.nameTooLong, invalid: peopleMore.nameInvalid }),
})
export type NameValues = z.infer<typeof nameSchema>
