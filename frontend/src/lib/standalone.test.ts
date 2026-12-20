import { afterEach, describe, expect, it, vi } from 'vitest'
import { isStandalone } from './standalone'

describe('isStandalone', () => {
  afterEach(() => {
    delete (window.navigator as { standalone?: boolean }).standalone
  })

  it('is false in a browser tab', () => {
    expect(isStandalone()).toBe(false)
  })

  it('is true when iOS says the page was opened from the home screen', () => {
    Object.defineProperty(window.navigator, 'standalone', { value: true, configurable: true })
    expect(isStandalone()).toBe(true)
  })

  it('is true in the standalone display mode', () => {
    const spy = vi
      .spyOn(window, 'matchMedia')
      .mockImplementation((q) => ({ matches: q === '(display-mode: standalone)' }) as MediaQueryList)
    expect(isStandalone()).toBe(true)
    spy.mockRestore()
  })
})
