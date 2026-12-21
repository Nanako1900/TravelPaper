/**
 * 提醒 (GET /me/attention). The server sends a kind and data, never a
 * sentence (data-model.md Attention); these phrase it. `subject` is the
 * user's own title, `who` a name or 你, `date` already formatted.
 */
export const attention = {
  booking_due: (subject: string, date: string | null) =>
    date ? `「${subject}」最晚 ${date} 要订` : `「${subject}」该订了`,
  /** An item with several options, none chosen; `date` is when it was to be decided by. */
  decision_due: (subject: string, date: string | null) =>
    date ? `「${subject}」还没定下选哪个，最晚 ${date} 要定` : `「${subject}」还没定下选哪个`,
  free_cancel_due: (subject: string, date: string | null) =>
    date ? `「${subject}」${date} 前可以免费取消` : `「${subject}」快过免费取消的期限了`,
  sale_opens: (subject: string, date: string | null) =>
    date ? `「${subject}」${date} 开售` : `「${subject}」快开售了`,
  transfer_to_confirm: (who: string) => `${who}说已经转给你了，等你确认收到`,
  expense_changed: (who: string, subject: string) => `${who}改了一笔账「${subject}」`,
  held_change_set: '你的 AI 有改动等你确认',
  restored: (who: string) => `${who}恢复了一个之前的版本`,
  final_set: (who: string) => `${who}定了稿`,
  deletion_needed: (who: string) => `${who}想删除这本书，等你同意`,
  removal_needed: (who: string, name: string) => `${who}想把${name}移出这本书，等你同意`,
  someone: '有人',
  untitled: '一项内容',
}
