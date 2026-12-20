import { useExpenses } from '@/api/expenses'

/**
 * Is the ledger really 已结清? Since openapi 0.7.0 the server's `settled` is
 * false while a shared expense is not fully counted (no rate and no 实际扣款,
 * or a refund that arrived still waiting for its rate). This keeps the same
 * rule on the page's copy of the expenses, so a stored answer from before the
 * last change never says 已结清 on its own. Also false until the expenses have loaded.
 */
export function useSettled(bookId: string, serverSettled: boolean): boolean {
  const all = useExpenses(bookId)
  if (!serverSettled || !all.isSuccess) return false
  return !all.data.items.some((e) => e.split.mode !== 'personal' && e.effective === null)
}
