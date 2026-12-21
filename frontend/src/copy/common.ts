/** Words shared by many screens. Short sentences, plain speech (product design §11). */
export const common = {
  appName: '旅书',
  back: '返回',
  retry: '重试',
  undo: '撤回',
  close: '关闭',
  cancel: '取消',
  save: '保存',
  saved: '已保存',
  loading: '正在加载',
  copy: '复制',
  copied: '已复制',
  viaAi: '经 AI',
  askAi: '让 AI 填',
  addOne: '加一项',
  archivedBanner: '这本书已归档，只能看，不能改。',
  /** Under a 配图 from elsewhere or made by an AI; nothing under our own (openapi 0.10.0). */
  photoCredit: { source: '来源：', ai: 'AI 生成', separator: ' · ' },
  you: '你',
  members: (n: number) => `${n} 位同行人`,
  /** The toast after an undo; see features/changes/revertMessage.ts. */
  revert: {
    done: '已撤回',
    none: '这期间有人又改过，没能撤回。',
    some: '有几处这期间被人改过，没有撤回。',
    /** Skipped because the money involved has been settled since (reason `settled`). */
    noneSettled: '账已经结清，没能撤回。',
    someSettled: '有几处涉及的账已经结清，没有撤回。',
  },
}

export const nav = {
  label: '主导航',
  today: '今天',
  itinerary: '行程',
  ledger: '账本',
  album: '图册',
  book: '旅书',
}

export const phase = {
  before: '出发前',
  during: '路上',
  after: '回来后',
} as const
