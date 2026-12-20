import { z } from 'zod'

/**
 * A person's name in a book (openapi `NameInput`, backend `members.Name`):
 * after trimming spaces at both ends, 1–20 Unicode code points. Emoji keep
 * their joiners (U+200D) and variation selectors (U+FE0F). Refused anywhere
 * in the text, even at the ends: control characters (tab and line breaks
 * included), line and paragraph separators, the zero-width space U+200B and
 * bidi controls.
 */
export const MAX_NAME_POINTS = 20

/** The spaces trimmed at both ends: Go's `strings.TrimSpace` minus what is refused anyway. */
function isEdgeSpace(cp: number): boolean {
  return (
    cp === 0x20 ||
    cp === 0xa0 ||
    cp === 0x1680 ||
    (cp >= 0x2000 && cp <= 0x200a) ||
    cp === 0x202f ||
    cp === 0x205f ||
    cp === 0x3000
  )
}

/** Controls, U+061C, U+200B, U+200E/F, U+2028–U+202E, U+2066–U+2069; a lone surrogate is no text either. */
function isRefused(cp: number): boolean {
  return (
    cp <= 0x1f ||
    (cp >= 0x7f && cp <= 0x9f) ||
    cp === 0x061c ||
    cp === 0x200b ||
    cp === 0x200e ||
    cp === 0x200f ||
    (cp >= 0x2028 && cp <= 0x202e) ||
    (cp >= 0x2066 && cp <= 0x2069) ||
    (cp >= 0xd800 && cp <= 0xdfff)
  )
}

const points = (s: string): number[] => Array.from(s, (c) => c.codePointAt(0) ?? 0)

/** Length as the contract counts it: Unicode code points, so an emoji is one, not two. */
export const pointCount = (s: string): number => Array.from(s).length

/** The name as the server keeps it: only the spaces above trimmed (not JS `trim`, which also takes U+FEFF). */
export function trimName(raw: string): string {
  const cps = points(raw)
  let start = 0
  let end = cps.length
  while (start < end && isEdgeSpace(cps[start] ?? 0)) start++
  while (end > start && isEdgeSpace(cps[end - 1] ?? 0)) end--
  return String.fromCodePoint(...cps.slice(start, end))
}

export type NameProblem = 'required' | 'tooLong' | 'invalid'

/** What is wrong with a typed name, or null when the server takes it. */
export function nameProblem(raw: string): NameProblem | null {
  if (points(raw).some(isRefused)) return 'invalid'
  const n = points(trimName(raw)).length
  if (n === 0) return 'required'
  return n > MAX_NAME_POINTS ? 'tooLong' : null
}

/** The zod field for a name: the problems in the given words, the trimmed name as its value. */
export function nameField(words: Record<NameProblem, string>) {
  return z
    .string()
    .superRefine((s, ctx) => {
      const problem = nameProblem(s)
      if (problem) ctx.addIssue({ code: 'custom', message: words[problem] })
    })
    .transform(trimName)
}
