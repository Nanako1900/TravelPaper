/**
 * 提醒 (GET /me/attention). The server sends a kind and data, never a
 * sentence (data-model.md Attention); these phrase it. `subject` is the
 * user's own title, `who` a name or 你, `date` already formatted.
 */
export const attention = {
  booking_due: (subject: string, date: string | null) =>
    date ? `「${subject}」最晚 ${date} 要订` : `「${subject}」该订了`,
  booking_overdue: (subject: string, date: string | null) =>
    date ? `「${subject}」${date} 前要订，已经过期了` : `「${subject}」该订了，已经过期了`,
  /** An item with several options, none chosen; `date` is when it was to be decided by. */
  decision_due: (subject: string, date: string | null) =>
    date ? `「${subject}」还没定下选哪个，最晚 ${date} 要定` : `「${subject}」还没定下选哪个`,
  free_cancel_due: (subject: string, date: string | null) =>
    date ? `「${subject}」${date} 前可以免费取消` : `「${subject}」快过免费取消的期限了`,
  sale_opens: (subject: string, date: string | null) =>
    date ? `「${subject}」${date} 开售` : `「${subject}」快开售了`,
  transfer_to_confirm: (who: string) => `${who}说已经转给你了，等你确认收到`,
  /** The recipient cannot confirm, so everyone is asked. */
  transfer_to_confirm_for: (who: string, to: string) =>
    `${who}标了一笔转给${to}的已转，对方现在确认不了，等同行人替TA确认`,
  transfer_received: (who: string) => `${who}确认收到了你转的钱`,
  expense_changed: (who: string, subject: string) => `${who}改了一笔账「${subject}」`,
  held_change_set: '你的 AI 有改动等你确认',
  restored: (who: string) => `${who}恢复了一个之前的版本`,
  final_set: (who: string) => `${who}定了稿`,
  deletion_needed: (who: string) => `${who}想删除这本书，等你同意`,
  removal_needed: (who: string, name: string) => `${who}想把${name}移出这本书，等你同意`,
  /** Added when a reminder goes to everyone because whoever it was meant for cannot act. */
  reassigned: (text: string, name: string) => `${text}，原来指给${name}，现在没人接手`,
  unclaimed: (text: string) => `${text}，还没人认领`,
  someone: '有人',
  someoneElse: '别人',
  untitled: '一项内容',
}
