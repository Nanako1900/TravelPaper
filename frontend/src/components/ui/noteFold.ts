import { useState } from 'react'

/** Lines a long note shows before "展开全文". */
const CLAMP_LINES = 4
/** Roughly what fits on one line of a 13px note in the phone column. */
const CHARS_PER_LINE = 22

/** Whether a note is long enough to fold: more lines, or more text, than the clamp shows. */
export function isLongNote(text: string): boolean {
  const lines = text.split('\n')
  const visual = lines.reduce((n, l) => n + Math.max(1, Math.ceil(l.length / CHARS_PER_LINE)), 0)
  return visual > CLAMP_LINES + 1
}

/** Folding state for a note whose toggle may have to sit outside the note (e.g. outside a row button). */
export function useNoteFold(text: string | null | undefined) {
  const [open, setOpen] = useState(false)
  const long = !!text && isLongNote(text)
  return { long, open, toggle: () => setOpen((o) => !o) }
}
