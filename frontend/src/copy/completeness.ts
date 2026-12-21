/**
 * 这一天还缺什么 (GET /books/{id}/completeness, the same check as the AI's
 * check_book). A plain hint, never a warning: most gaps are for the AI to fill.
 *
 * Deliberately NOT part of `copy` (copy/index.ts): only the lazy itinerary
 * shows these words. Import it directly: `import { completeness } from '@/copy/completeness'`.
 */
export const completeness = {
  summary: (n: number) => `这一天还缺 ${n} 处`,
  show: '看看缺什么',
  hide: '收起',
  listLabel: '这一天还缺的内容',
  aiHint: '这些通常可以交给你的 AI 去补：让它读一下这一天，再按缺的地方填好。',
  connectAi: '连接 AI',
  /** `what` is the item's (or option's) title, already quoted where needed. */
  codes: {
    missing_day_city: () => '这一天还没写城市',
    missing_day_title: () => '这一天还没有标题',
    empty_day: () => '这一天还没有安排',
    missing_day_photo: () => '这一天还没有配图',
    missing_time: (what: string) => `${what}没写时间`,
    missing_address: (what: string) => `${what}缺地址`,
    missing_item_photo: (what: string) => `${what}缺配图`,
    missing_booking: (what: string) => `${what}要订，但还没关联预订`,
    title_has_city: (what: string) => `${what}的标题里带了城市名`,
    title_has_status: (what: string) => `${what}的标题里写了「待定」「已订」这类字`,
    too_few_candidates: (what: string) => `${what}的备选不到两个`,
    missing_candidate_estimate: (what: string) => `${what}没有估价`,
    missing_candidate_link: (what: string) => `${what}没有链接`,
    missing_candidate_address: (what: string) => `${what}缺地址`,
    missing_candidate_photo: (what: string) => `${what}没有图片`,
    time_order_conflict: (what: string, previous: string) => `${previous}和${what}的时间先后对不上`,
  } as Record<string, ((what: string, other: string) => string) | undefined>,
  undecided: (what: string, date: string | null) => (date ? `${what}还没定，${date}前要定` : `${what}还没定`),
  missingLeg: (from: string, to: string) => `${from}到${to}之间还没写怎么走`,
  /** A code this build does not know yet. */
  unknown: '还有一处要补，打开看看',
  quote: (title: string) => `「${title}」`,
  candidateOf: (item: string, candidate: string) => `${item}的备选「${candidate}」`,
  stay: '住处',
  someItem: '某一项',
}
