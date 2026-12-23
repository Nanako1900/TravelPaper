/**
 * Words for the offline pieces that only lazy chunks show: the update bar, the
 * outbox in the 账本 and the 记一笔 sheet, the voucher mark (README "Offline").
 *
 * Deliberately NOT part of `copy` (copy/index.ts): everything in `copy` lands
 * in the entry chunk, which is at Vite's 500 kB warning. Import it directly
 * (`import { offlineMore } from '@/copy/offlineMore'`) and only from code
 * that is already lazily loaded. The words a first screen needs are in
 * `copy.offline`.
 */
export const offlineMore = {
  /** The one quiet line above the bottom tabs. */
  status: {
    offline: '离线',
    offlineReading: '看的是存在手机里的内容',
    pending: (n: number) => `${n} 笔账待同步`,
    syncNow: '现在同步',
    syncing: '正在同步…',
    needsLogin: '登录过期了，登录后自动同步',
    login: '去登录',
  },
  update: { text: '有新版本', reload: '刷新' },
  outbox: {
    heading: '还没同步',
    tag: { waiting: '待同步', sending: '正在同步', failed: '没记上', check: '请核对' },
    open: (what: string) => `看没同步的一笔：${what}`,
    sheetTitle: '没同步的一笔',
    waitingBody: '存在这台手机上，连上网络后自动发出。',
    failedBody: (reason: string) => `服务器没收下这笔：${reason}`,
    receiptFailed: (reason: string) => `账已经记上了，小票没传上：${reason}`,
    checkBody: '这笔一天多以前发出过，但一直没收到回音，可能已经记上了。先在明细里找一找，确定没有再发。',
    edit: '改一改',
    sendAnyway: '确定没有，发出去',
    discard: '丢掉这笔',
    discardReceipt: '不要这张小票了',
    close: '先放着',
    /** Shown in the 记一笔 sheet when the expense went into the outbox. */
    queuedTitle: '已记下 · 待同步',
    queuedBody: '现在连不上网络。这笔先存在手机里，连上后自动发出，账本里标着「待同步」。',
    receiptQueued: '小票也存好了，账发出后跟着传。',
    receiptTooBig: '小票太大，没法先存在手机里。账发出后，到这笔账里再补拍。',
    undo: '撤回这笔',
    alreadySent: '这一笔刚才已经发出去了，关掉这里看结果。',
    summaryNote: (n: number) => `还有 ${n} 笔没同步，上面的数还没算进去。`,
    summaryEstimate: (text: string) => `算上它们估计${text}，同步后以账本为准。`,
  },
  voucher: { saved: '已存到手机', notSaved: '没存到手机里' },
  /** 我的旅书: my unsent expenses of a book I can no longer open (left, removed or deleted). */
  unreachable: {
    heading: '发不出去的账',
    body: '这些账记在你现在打不开的书里（已经退出，或者书删了），服务器不会收。书恢复了会接着发；不要了就丢掉。',
    line: (date: string, book: string) => `${date} · 记在${book}`,
    someBook: '一本打不开的书',
    discard: '丢掉这笔',
    discardOf: (what: string) => `丢掉「${what}」`,
    discarded: '已丢掉这笔',
    busy: '这笔正在发，等一下再丢。',
  },
}
