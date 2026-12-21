import type { ItemTime } from '@/api/types'

/**
 * The reference time of a period label (openapi ItemTime, 0.10.0): the whole
 * label, trimmed, English ignoring case. Anything else is a custom period.
 */
const PERIOD_REFERENCE: [string[], string][] = [
  [['凌晨', 'pre-dawn'], '03:00'],
  [['清晨', 'dawn'], '06:00'],
  [['早上', 'early', '早晨', '早饭', '早餐', 'breakfast'], '08:00'],
  [['上午', 'morning'], '09:00'],
  [['中午', 'noon', '午饭', '午餐', 'lunch'], '12:00'],
  [['下午', 'afternoon', '下午茶'], '15:00'],
  [['傍晚', 'dusk', '黄昏'], '18:00'],
  [['晚上', 'evening', '夜', '晚饭', '晚餐', 'dinner'], '20:00'],
  [['深夜', 'night'], '23:00'],
]

export function periodReference(label: string): string | null {
  const key = label.trim().toLowerCase()
  return PERIOD_REFERENCE.find(([words]) => words.includes(key))?.[1] ?? null
}

/**
 * Where an item's time puts it in a day, as a string that sorts: a clock time
 * or a known period at its time, then custom periods, then no time. Used when
 * an item is added (the server places it the same way); not written back.
 */
export function timeOrderKey(time: ItemTime): string {
  if (time.kind === 'exact' || time.kind === 'range') return `0 ${time.start}`
  if (time.kind === 'period') {
    const ref = periodReference(time.label)
    return ref ? `0 ${ref}` : '1'
  }
  return '2'
}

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
