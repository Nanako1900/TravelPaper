/**
 * How wide each column of a Markdown table may shrink before the table
 * scrolls sideways instead. Without a floor, a phone squeezes an 8-column
 * table until Chinese text stacks one character per line.
 *
 * Widths are in em of the table's font. A CJK character is about 1em, other
 * characters about 0.55em.
 */
import type { Inline } from './markdownParse'

/** Above this many columns the table may scroll; at or below, it always fits the column. */
export const FIT_COLUMNS = 3
/** Total floor for a table that has to fit (≈ 20em of 14px in a 343px column with cell padding). */
const FIT_BUDGET_EM = 19
/** A cell no narrower than this… */
const MIN_EM = 3
/** …and its floor never wider than this; longer text wraps inside it. */
const MAX_EM = 12

function flat(xs: Inline[]): string {
  return xs.map((x) => (x.kind === 'text' ? x.text : x.kind === 'break' ? '\n' : flat(x.children))).join('')
}

/** Rough rendered width in em of the longest line of a cell. */
export function textEm(text: string): number {
  let widest = 0
  for (const line of text.split('\n')) {
    let w = 0
    for (const ch of line) w += /[\u2e80-\u9fff\uac00-\ud7af\uf900-\ufaff\uff00-\uffef]/.test(ch) ? 1 : 0.55
    widest = Math.max(widest, w)
  }
  return widest
}

/** A short cell stays on one line; a long one wraps to about three lines. */
function floorFor(em: number): number {
  const want = em <= 7 ? em : Math.max(7, em / 3)
  return Math.min(MAX_EM, Math.max(MIN_EM, Math.ceil(want * 2) / 2))
}

/** One floor per column, in em. Tables with few columns are scaled down to fit without scrolling. */
export function columnMinWidths(head: Inline[][], rows: Inline[][][]): number[] {
  const floors = head.map((h, c) => {
    const widest = Math.max(textEm(flat(h)), ...rows.map((r) => textEm(flat(r[c] ?? []))))
    return floorFor(widest)
  })
  if (floors.length > FIT_COLUMNS) return floors
  const total = floors.reduce((a, b) => a + b, 0)
  if (total <= FIT_BUDGET_EM) return floors
  return floors.map((f) => Math.max(MIN_EM, Math.floor((f * FIT_BUDGET_EM * 2) / total) / 2))
}
