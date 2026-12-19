import { screen, within } from '@testing-library/react'
import type { Item } from '@/api/types'
import { db } from '@/mocks/db'
import { uuid } from '@/mocks/ids'

/** The difference row whose title is `title`, inside the comparison. */
export function diffRow(title: string): HTMLElement {
  const compare = screen.getByRole('region', { name: '对比' })
  const el = within(compare).getByText(title).closest('li')
  if (!el) throw new Error(`no difference for ${title}`)
  return el
}

/** One version in 各版, by its worded name. */
export function version(name: string | RegExp): HTMLElement {
  return within(screen.getByRole('region', { name: '各版' })).getByRole('listitem', { name })
}

export const sampleItem = (n: number): Item | undefined => db.items.find((i) => i.id === uuid(0x200 + n))
