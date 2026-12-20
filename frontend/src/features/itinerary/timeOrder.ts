import type { ItemTime } from '@/api/types'

/**
 * When a period of the day ends, by the words a period label usually has.
 * Checked in order, so the more specific words come first.
 */
const PERIOD_ENDS: [RegExp, number][] = [
  [/凌晨/, 6],
  [/清晨|早上|早晨|早饭|早餐/, 9],
  [/上午/, 12],
  [/中午|午饭|午餐/, 14],
  [/下午/, 18],
  [/傍晚|黄昏/, 19],
  [/晚上|晚饭|晚餐|夜/, 24],
]

/** The hour a period label ends, or null for a label we cannot place ("随时", "雨天"). */
export function periodEndHour(label: string): number | null {
  return PERIOD_ENDS.find(([re]) => re.test(label))?.[1] ?? null
}

const minutes = (hhmm: string) => {
  const [h = '0', m = '0'] = hhmm.split(':')
  return Number(h) * 60 + Number(m)
}

/**
 * Items with only a period (中午, 下午…) that the list shows after a clock time
 * later than that period: e.g. "中午 · 午饭" after the 18:00 dinner. The order
 * comes from the server's `sort` and is not changed here; the page only marks
 * these so the list does not read as if lunch came after dinner.
 *
 * Returns item id → the latest clock time listed before it ("18:00").
 */
export function periodsOutOfOrder(items: { id: string; time: ItemTime }[]): Map<string, string> {
  const out = new Map<string, string>()
  let latest: string | null = null
  for (const it of items) {
    if (it.time.kind === 'exact' || it.time.kind === 'range') {
      if (latest === null || minutes(it.time.start) > minutes(latest)) latest = it.time.start
    } else if (it.time.kind === 'period' && latest !== null) {
      const end = periodEndHour(it.time.label)
      if (end !== null && minutes(latest) >= end * 60) out.set(it.id, latest)
    }
  }
  return out
}
