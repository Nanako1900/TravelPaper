/**
 * The Markdown subset page bodies and journal entries use (data-model.md
 * Page.body_md): headings, paragraphs, lists, **bold**, [links](https://…)
 * and tables. It parses to plain data; Markdown.tsx renders it as React
 * elements. HTML is never interpreted: `<script>` is just text here, and a
 * link whose address is not http(s) becomes its label without a link.
 */
import { safeHttpUrl } from '@/lib/maps'

export type Inline =
  | { kind: 'text'; text: string }
  | { kind: 'strong'; children: Inline[] }
  | { kind: 'link'; href: string; children: Inline[] }
  | { kind: 'break' }

export type Block =
  | { kind: 'heading'; level: 1 | 2 | 3; content: Inline[] }
  | { kind: 'paragraph'; content: Inline[] }
  | { kind: 'quote'; content: Inline[] }
  | { kind: 'list'; ordered: boolean; start: number; items: Inline[][] }
  | { kind: 'table'; head: Inline[][]; rows: Inline[][][] }

const HEADING = /^(#{1,6})\s+(.*)$/
const BULLET = /^\s*[-*+]\s+(.*)$/
const NUMBERED = /^\s*(\d{1,9})[.)]\s+(.*)$/
const QUOTE = /^>\s?(.*)$/
const TABLE_RULE = /^\s*\|?\s*:?-{3,}:?\s*(\|\s*:?-{3,}:?\s*)*\|?\s*$/
const INLINE = /\*\*(.+?)\*\*|\[([^\]\n]+)\]\(([^)\s]+)\)/g

/** `**bold**` and `[label](url)`; everything else is text. */
export function parseInline(src: string): Inline[] {
  const out: Inline[] = []
  let last = 0
  for (const m of src.matchAll(INLINE)) {
    const at = m.index
    if (at > last) out.push({ kind: 'text', text: src.slice(last, at) })
    const [, bold, label, url] = m
    if (bold !== undefined) out.push({ kind: 'strong', children: parseInline(bold) })
    else if (label !== undefined) {
      const href = safeHttpUrl(url)
      const children = parseInline(label)
      if (href) out.push({ kind: 'link', href, children })
      else out.push(...children)
    }
    last = at + m[0].length
  }
  if (last < src.length) out.push({ kind: 'text', text: src.slice(last) })
  return out
}

/** Lines joined with a line break between them. */
function joinLines(lines: string[]): Inline[] {
  return lines.flatMap((l, i) => (i === 0 ? parseInline(l) : [{ kind: 'break' } as Inline, ...parseInline(l)]))
}

function cells(line: string): string[] {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((c) => c.trim())
}

const isTableStart = (lines: string[], i: number) =>
  (lines[i] ?? '').includes('|') && TABLE_RULE.test(lines[i + 1] ?? '') && (lines[i + 1] ?? '').includes('-')

function startsBlock(lines: string[], i: number): boolean {
  const l = lines[i] ?? ''
  return HEADING.test(l) || BULLET.test(l) || NUMBERED.test(l) || QUOTE.test(l) || isTableStart(lines, i)
}

type Step = { block: Block; next: number }

function readTable(lines: string[], i: number): Step {
  const head = cells(lines[i] ?? '')
  const rows: Inline[][][] = []
  let j = i + 2
  for (; j < lines.length && (lines[j] ?? '').includes('|') && (lines[j] ?? '').trim(); j++) {
    const row = cells(lines[j] ?? '')
    rows.push(head.map((_, k) => parseInline(row[k] ?? '')))
  }
  return { block: { kind: 'table', head: head.map(parseInline), rows }, next: j }
}

function readList(lines: string[], i: number, ordered: boolean): Step {
  const marker = ordered ? NUMBERED : BULLET
  const items: string[][] = []
  const start = ordered ? Number(NUMBERED.exec(lines[i] ?? '')?.[1] ?? 1) : 1
  let j = i
  for (; j < lines.length; j++) {
    const l = lines[j] ?? ''
    const m = marker.exec(l)
    if (m) items.push([(ordered ? m[2] : m[1]) ?? ''])
    else if (l.trim() && /^\s+/.test(l) && !startsBlock(lines, j)) items.at(-1)?.push(l.trim())
    else break
  }
  return { block: { kind: 'list', ordered, start, items: items.map(joinLines) }, next: j }
}

function readRun(lines: string[], i: number, quote: boolean): Step {
  const run: string[] = []
  let j = i
  for (; j < lines.length; j++) {
    const l = lines[j] ?? ''
    if (!l.trim()) break
    if (quote) {
      const m = QUOTE.exec(l)
      if (!m) break
      run.push(m[1] ?? '')
    } else {
      if (j > i && startsBlock(lines, j)) break
      run.push(l.trim())
    }
  }
  const content = joinLines(run)
  return { block: quote ? { kind: 'quote', content } : { kind: 'paragraph', content }, next: j }
}

function readBlock(lines: string[], i: number): Step {
  const l = lines[i] ?? ''
  const h = HEADING.exec(l)
  if (h) {
    const level = Math.min(h[1]?.length ?? 1, 3) as 1 | 2 | 3
    return { block: { kind: 'heading', level, content: parseInline((h[2] ?? '').trim()) }, next: i + 1 }
  }
  if (isTableStart(lines, i)) return readTable(lines, i)
  if (BULLET.test(l)) return readList(lines, i, false)
  if (NUMBERED.test(l)) return readList(lines, i, true)
  return readRun(lines, i, QUOTE.test(l))
}

export function parseMarkdown(src: string): Block[] {
  const lines = src.replace(/\r\n?/g, '\n').split('\n')
  const blocks: Block[] = []
  let i = 0
  while (i < lines.length) {
    if (!(lines[i] ?? '').trim()) {
      i++
      continue
    }
    const step = readBlock(lines, i)
    blocks.push(step.block)
    i = Math.max(step.next, i + 1)
  }
  return blocks
}

/** The text without markup, e.g. for a one-line preview. */
export function plainText(src: string): string {
  const flat = (xs: Inline[]): string =>
    xs.map((x) => (x.kind === 'text' ? x.text : x.kind === 'break' ? ' ' : flat(x.children))).join('')
  return parseMarkdown(src)
    .map((b) =>
      b.kind === 'list'
        ? b.items.map(flat).join(' ')
        : b.kind === 'table'
          ? [b.head, ...b.rows].map((r) => r.map(flat).join(' ')).join(' ')
          : flat(b.content),
    )
    .join(' ')
}

const normTitle = (s: string) =>
  s
    .replace(/[*_`#]/g, '')
    .replace(/[\s\p{P}\p{S}]+/gu, '')
    .toLowerCase()

/**
 * A page body without its first line when that line is a heading that only
 * repeats the page's title (an AI tends to open the body with it): equal, or
 * one a prefix of the other. Display only; the stored body is unchanged.
 */
export function stripLeadingTitle(src: string, title: string): string {
  const lines = src.replace(/\r\n?/g, '\n').split('\n')
  const first = lines.findIndex((l) => l.trim() !== '')
  if (first < 0) return src
  const h = HEADING.exec(lines[first] ?? '')
  if (!h) return src
  const a = normTitle(h[2] ?? '')
  const b = normTitle(title)
  if (!a || !b || !(a.startsWith(b) || b.startsWith(a))) return src
  return lines.slice(first + 1).join('\n')
}
