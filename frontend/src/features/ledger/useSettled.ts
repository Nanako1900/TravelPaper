import { useExpenses } from '@/api/expenses'

/**
 * Is the ledger really 已结清? The server's `settled` only looks at what it
 * could count; a shared expense it could not convert (no agreed rate, no 实际扣款)
 * is left out of the balances. PM decision: while any such expense exists,
 * never say 已结清. Also false until the expenses have loaded.
 * (The backend has not taken this rule yet; the mock has.)
 */
export function useSettled(bookId: string, serverSettled: boolean): boolean {
  const all = useExpenses(bookId)
  if (!serverSettled || !all.isSuccess) return false
  return !all.data.items.some((e) => e.split.mode !== 'personal' && e.effective === null)
}
