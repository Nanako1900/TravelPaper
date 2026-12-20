import { z } from 'zod'
import { copy } from '@/copy'

const t = copy.settings.members

/** A member's name in this book: 1–20 characters (data-model.md Member.name). */
export const nameSchema = z.object({ name: z.string().trim().min(1, t.nameRequired).max(20, t.nameTooLong) })
export type NameValues = z.infer<typeof nameSchema>
