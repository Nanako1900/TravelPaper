import { screen, within } from '@testing-library/react'

/** The timeline's row titles, in order. */
export function timelineTitles(): string[] {
  const list = screen.getByRole('list', { name: /的安排$/ })
  return within(list)
    .getAllByRole('button')
    .map((b) => b.textContent ?? '')
}
