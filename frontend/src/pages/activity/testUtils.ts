import { screen } from '@testing-library/react'

/** The 动态 entry whose text includes `text`. */
export function entry(text: string): HTMLElement {
  const el = screen.getByText(text).closest('li')
  if (!el) throw new Error(`no entry for ${text}`)
  return el
}
