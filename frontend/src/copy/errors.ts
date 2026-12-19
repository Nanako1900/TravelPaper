import type { ApiErrorCode } from '@/api/errors'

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
  rule_violation: '这样改不符合规则，看一下金额和人数。',
  rate_limited: '操作太快了，等一会儿再试。',
  payload_too_large: '文件太大了，单个不能超过 20 MB。',
  internal: '服务器出了点问题，过一会儿再试。',
  network: '连不上服务器，看看网络再试。',
  unknown: '出了点问题，再试一次。',
}

export const errorCopy = {
  loadFailed: '没能加载出来。',
  conflictTitle: '有人刚改过这条',
  conflictBy: (name: string) => `${name}刚改过这条`,
  conflictTheirs: '现在的样子',
  useTheirs: '用对方的',
  useMine: '还是用我的',
}
