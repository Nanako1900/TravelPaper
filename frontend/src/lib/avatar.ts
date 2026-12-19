/** Member.color is an index into the --color-member-N tokens (index.css). */
const MEMBER_BG = [
  'bg-member-0',
  'bg-member-1',
  'bg-member-2',
  'bg-member-3',
  'bg-member-4',
  'bg-member-5',
  'bg-member-6',
  'bg-member-7',
] as const

export function memberBgClass(color: number): string {
  const i = ((Math.trunc(color) % MEMBER_BG.length) + MEMBER_BG.length) % MEMBER_BG.length
  return MEMBER_BG[i] ?? MEMBER_BG[0]
}

/** The first character of a name, safe for surrogate pairs. */
export function initial(name: string): string {
  return Array.from(name.trim())[0] ?? '?'
}
