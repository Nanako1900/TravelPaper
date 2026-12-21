/**
 * 备选: an item still being decided between 2–6 options (a stay, a meal, a
 * ride, a sight), with the day to decide by (openapi Candidate, 0.10.0).
 *
 * Deliberately NOT part of `copy` (copy/index.ts): only the lazy itinerary
 * shows these words. Import it directly: `import { candidates } from '@/copy/candidates'`.
 */
export const candidates = {
  /** On the timeline and the detail's head: one glance says it is not settled. */
  tag: (n: number) => `待定 · ${n} 个备选`,
  sep: ' · ',
  by: (date: string) => `${date}前决定`,
  overdue: (date: string) => `已过 ${date}，还没定`,
  heading: (n: number) => `还在选：${n} 个备选`,
  chosenHeading: (n: number) => `从 ${n} 个备选里定下的`,
  deadline: (date: string) => `最晚 ${date} 定下来。`,
  deadlinePassed: (date: string) => `原定 ${date} 前决定，已经过了。`,
  compareHint: '左右滑动比较，看好了就定下。',
  listLabel: '各个备选',
  option: (n: number, total: number, name: string) => `第 ${n} 个，共 ${total} 个：${name}`,
  choose: (type: string) => (type === 'stay' || type === 'food' ? '定下这家' : '定下这个'),
  change: '改选这个',
  /** The button's name for screen readers: its words, then which option. */
  named: (action: string, name: string) => `${action}：${name}`,
  chosen: '已定下',
  showOthers: (n: number) => `看另外 ${n} 个备选`,
  hideOthers: '收起其他备选',
  withdraw: '撤回决定',
  withdrawHint: '撤回后回到「待定」，备选都还在。',
  estimate: '估价',
  perPerson: '每人',
  address: '地址',
  noAddress: '还没有地址',
  noEstimate: '还没有估价',
  links: '链接',
  note: '备注',
  photoAlt: (name: string) => `${name}的图片`,
  done: (name: string) => `已定下：${name}`,
  withdrawn: '已撤回决定',
  conflict: (who: string) => `${who}刚改过这一项，已换成最新的内容，看一眼再定。`,
  someone: '有人',
}
