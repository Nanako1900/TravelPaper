import { act } from '@testing-library/react'
import { vi } from 'vitest'

/**
 * Hold back the answer to the next `method` request: the mock server handles it
 * at once, the page hears of it only after `release()`, which waits until the
 * page has dealt with it. Later ones pass.
 */
export function holdResponse(method: string): { answered: Promise<number>; release: () => Promise<void> } {
  let letGo = () => {}
  const released = new Promise<void>((resolve) => (letGo = resolve))
  let answer: (status: number) => void = () => {}
  const answered = new Promise<number>((resolve) => (answer = resolve))
  const real = globalThis.fetch
  let held = false
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
    const mine = !held && init?.method === method
    if (mine) held = true
    const res = await real(input, init)
    if (mine) {
      answer(res.status)
      await released
    }
    return res
  })
  const release = async () => {
    letGo()
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)))
  }
  return { answered, release }
}
