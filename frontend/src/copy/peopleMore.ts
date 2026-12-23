/**
 * Words about people who left, names nobody has claimed and acting for
 * someone else (openapi 0.7.0): 这本书的设置, 怎么结清 and 我的旅书 right
 * after leaving. Only lazily loaded code shows them.
 *
 * Deliberately NOT part of `copy` (copy/index.ts), like copy/offlineMore.ts:
 * everything in `copy` lands in the entry chunk, which is at Vite's 500 kB
 * warning. Import it directly (`import { peopleMore } from '@/copy/peopleMore'`)
 * and only from code that is already lazily loaded.
 */
export const peopleMore = {
  /** A member's name: what the server refuses besides empty and too long (openapi NameInput). */
  nameInvalid: '名字里不能有换行、制表符或看不见的控制字符',
  members: {
    leaveLastBody:
      '你是书里最后一个登录过的人。退出后这本书会被删除，7 天内你可以在"我的旅书"里恢复，恢复后你也回到书里。',
    leaveOpenMarks: (n: number) =>
      `你标了已转、对方还没确认的有 ${n} 笔。退出后你还可以在"我的旅书"里撤回，书里的同行人也能替你撤回。`,
    leaveUnsent: (n: number) =>
      `手机里还有 ${n} 笔账没同步。退出后就记不进这本书了，先联网同步再退出；没同步的会留在"我的旅书"里，可以丢掉。`,
    leftDeletedToast: '你已经退出，这本书已删除，7 天内可以恢复',
    removeUnclaimedBody: '还没登录的名字可以直接移出，不用别人同意。记过的账和安排都留着，移出后可以撤回。',
    removeUnclaimedConfirm: '移出',
    removedUnclaimed: (name: string) => `已把${name}移出`,
  },
  settle: {
    confirmFor: (to: string) => `替${to}确认收到`,
    confirmForHint: (to: string) => `${to}已经不在书里了。确实收到了的话，你可以替TA确认。`,
    confirmForUnclaimedHint: (to: string) => `${to}还没登录。确实收到了的话，你可以替TA确认。`,
    cancelFor: (from: string) => `替${from}撤回已转`,
    cancelForHint: (from: string) => `${from}已经不在书里了。这笔要是没转成，你可以替TA撤回。`,
    cancelOneStepHint: '这笔是你标的，标完就算结清。标错了可以撤回。',
    /** 已收到: the recipient records a payment nobody marked (openapi 0.13.0). */
    received: '已收到',
    receivedHint: (from: string) => `等${from}标为已转。钱已经到了的话，直接点「已收到」就行。`,
    toastReceived: '已记下这笔收款',
    toastReceivedConfirmed: '对方已经标过已转，已确认收到那一笔',
    cancelReceived: '撤回收款',
    cancelReceivedHint: '这笔收款是你记的，记错了可以撤回。',
    toastCancelReceived: '已撤回这笔收款',
    alreadySentTitle: '没有再记一笔',
    alreadySent: (from: string, amount: string) =>
      `${from}已经标了一笔 ${amount} 的已转，等你确认，和这次的金额对不上。先核对那一笔。`,
    seeAlreadySent: '看那一笔',
    dismiss: '知道了',
    toastCancelFor: (from: string) => `已替${from}撤回已转`,
    toastConfirmFor: (to: string) => `已替${to}确认收到`,
  },
  /** 我的旅书 right after leaving a book with a 已转 still in flight (pages/home/LeftMarks). */
  leftBook: {
    heading: (title: string) => `刚退出的《${title}》`,
    body: '你标了已转、对方还没确认的转账，退出后仍可以撤回。对方确认后就不能撤回了。',
    line: (to: string) => `你 → ${to}`,
    waiting: '等对方确认',
    withdraw: '撤回',
    withdrawFor: (to: string) => `撤回转给${to}的已转`,
    withdrawn: '已撤回',
    withdrawnToast: '已撤回这笔已转',
    gone: '已经处理过了：对方确认了，或已经撤回',
    someone: '同行人',
  },
}
