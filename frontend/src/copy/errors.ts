import type { ApiErrorCode } from '@/api/errors'
import type { components } from '@/api/schema.gen'

type RuleName = components['schemas']['RuleName']

/** Chinese for every error code. Backend `message` is never shown (AGENTS.md 红线 9). */
export const errorMessages: Record<ApiErrorCode, string> = {
  invalid_request: '有几处填得不对，改一下再试。',
  unauthenticated: '登录已过期，请重新登录。',
  forbidden: '你没有权限做这件事。',
  human_only: '这件事只能你本人在网页上做。',
  not_found: '找不到这条内容，可能已经被删掉了。',
  version_conflict: '有人刚改过这条。',
  needs_second_approval: '这件事需要另一位同行人同意。',
  book_archived: '这本书已归档，只能看，不能改。',
  method_not_allowed: '这个操作现在用不了，刷新页面再试。',
  rule_violation: '这样改不符合规则，刷新看看再试。',
  transfer_already_sent: '已经有一笔已转在等确认，先处理那一笔，没有再记。',
  rate_limited: '操作太快了，等一会儿再试。',
  payload_too_large: '文件太大了，单个不能超过 20 MB。',
  internal: '服务器出了点问题，过一会儿再试。',
  unavailable: '服务暂时不可用，过一会儿再试。',
  album_full: '这本书的图册已经满了。',
  upload_reservation_limit: '没传完的照片太多了，先传完或放弃几张再传。',
  checksum_mismatch: '文件传输不完整，再传一次。',
  video_not_supported: '图册暂时不收视频。',
  unsupported_album_file: '这个文件不是能识别的照片格式。',
  preview_not_ready: '这张照片的预览还没生成好，过一会儿再试。',
  download_in_progress: '已经有一个压缩包在下载，等它下完再试。',
  upload_in_progress: '这张照片正在上传，等一会儿。',
  album_busy: '服务器正忙，等一会儿再试。',
  download_limit: '待下载的批次太多了，过几分钟再试。',
  network: '连不上服务器，看看网络再试。',
  unknown: '出了点问题，再试一次。',
}

export const errorCopy = {
  loadFailed: '没能加载出来。',
  conflictTitle: '有人刚改过这条',
  conflictBy: (name: string) => `${name}刚改过这条`,
  conflictTheirs: '现在的样子',
  conflictLate: '刚才的改动没有保存，有人先改过。',
  useTheirs: '用对方的',
  useMine: '还是用我的',
}

/**
 * 422 rule_violation: one sentence per rule in openapi's closed set
 * (`RuleName`), so the user learns what to change instead of a generic line.
 */
export const ruleMessages: Record<RuleName, string> = {
  already_confirmed: '对方已经确认收到，不能再撤回了。',
  already_exists: '已经有一条一样的了，刷新看看。',
  amount_out_of_range: '金额太大了，超出了能记的范围。',
  attachment_already_filed: '这个文件已经归到别处了。',
  attachment_limit: '这里的文件已经够多了，先删掉几个再传。',
  booking_already_claimed: '这项预订已经有人认领了。',
  booking_payment_required: '标为已订时要填付了多少钱。',
  candidate_limit: '备选最少 2 个、最多 6 个。',
  candidate_selected: '这个备选已经定下了，先撤回决定再删。',
  candidate_type: '只有住宿、吃饭、交通和景点能放几个备选。',
  change_set_not_appendable: '这组改动已经结束，不能再往里加了。',
  date_outside_book: '日期不在这趟旅行的日子里。',
  day_item_limit: '这一天的安排已经满了，先删掉几项再加。',
  expense_visibility_fixed: '记好之后不能在「只算自己」和「大家分摊」之间切换，删掉重记一笔。',
  idempotency_key_reused: '这次提交和上一次对不上，刷新页面再试。',
  invalid_date_range: '结束日期不能早于开始日期，整趟最长 366 天。',
  invalid_leg_endpoints: '这段路的起点和终点不对，要连着同一天相邻的两项。',
  invalid_move_target: '没法移到那里，换个位置试试。',
  invalid_refund_transition: '退税状态不能这样改。',
  invalid_time_range: '结束时间不能早于开始时间。',
  item_type_details_mismatch: '类型和详情对不上：改类型时要清掉原来的交通或住宿信息。',
  item_undecided: '这一项还没定下选哪个，定下之后才能订。',
  member_already_claimed: '这个名字已经有人认领了。',
  member_limit: '同行人已经满 12 位了。',
  member_name_taken: '已经有同名的同行人了，换个名字。',
  no_final: '还没有定稿，先设一个定稿。',
  no_pending_request: '这个申请已经不在了，刷新看看。',
  not_applied: '这组改动现在不能撤回。',
  not_held: '这组改动已经处理过了。',
  not_sent: '这笔转账还没标为已转，或者已经确认过了。',
  payers_total: '各人付的钱加起来要等于总额。',
  pending_request_exists: '已经有一个申请在等同意了。',
  personal_is_mine: '只算自己的账，付款人只能是你自己。',
  photo_limit: '这里的配图已经够多了。',
  photo_origin_restricted: '这张配图的来源不符合要求。',
  receipt_exceeds_balance: '超过了现在还欠的数，没有记。余额已经刷新，核对一下。',
  refunded_amount_required: '标为已退时要填退回了多少钱。',
  settle_currency_locked: '已经记过账，结算货币不能再改。',
  split_total: '各人分摊的钱加起来要等于总额。',
  storage_quota_exceeded: '上传空间不够了，先删掉一些文件，或者联系管理员。',
  tax_included_exceeds_amount: '含税金额不能超过这笔账的金额。',
  tax_refund_exceeds_included: '到账的退税不能超过含税金额，改一下金额或清掉退税。',
}
