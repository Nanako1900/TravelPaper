import type { ItemType } from '@/api/types'
import { CATEGORIES } from '../expenseForm'

/** The category of my last 记一笔, per book, on this device only (product design §6.1). */
const key = (bookId: string) => `travelpaper.ledger.lastCategory.${bookId}`

export function readLastCategory(bookId: string): ItemType | undefined {
  try {
    const v = window.localStorage.getItem(key(bookId))
    return CATEGORIES.find((c) => c === v)
  } catch {
    return undefined
  }
}

export function rememberCategory(bookId: string, category: string): void {
  if (!CATEGORIES.some((c) => c === category)) return
  try {
    window.localStorage.setItem(key(bookId), category)
  } catch {
    // Private mode or full storage: nothing to remember, the default still works.
  }
}
