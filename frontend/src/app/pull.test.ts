import { afterEach, describe, expect, it } from 'vitest'
import { canStartPull, PULL_MAX, PULL_TRIGGER, pullDistance } from './pull'

describe('pullDistance', () => {
  it('lags behind the finger and stops at a maximum', () => {
    expect(pullDistance(-20)).toBe(0)
    expect(pullDistance(40)).toBe(20)
    expect(pullDistance(PULL_TRIGGER * 2)).toBe(PULL_TRIGGER)
    expect(pullDistance(1000)).toBe(PULL_MAX)
  })
})

describe('canStartPull', () => {
  afterEach(() => {
    document.body.innerHTML = ''
    document.documentElement.style.overflow = ''
  })

  it('starts at the top of the page', () => {
    const el = document.createElement('p')
    document.body.append(el)
    expect(canStartPull(el, 0)).toBe(true)
  })

  it('does not start once the page is scrolled', () => {
    expect(canStartPull(document.body, 12)).toBe(false)
  })

  it('does not start inside an open sheet or viewer, or while the page behind is locked', () => {
    const dialog = document.createElement('div')
    dialog.setAttribute('aria-modal', 'true')
    const inner = document.createElement('button')
    dialog.append(inner)
    document.body.append(dialog)
    expect(canStartPull(inner, 0)).toBe(false)

    document.documentElement.style.overflow = 'hidden'
    expect(canStartPull(document.body, 0)).toBe(false)
  })

  it('does not start inside a box that is scrolled down on its own', () => {
    const box = document.createElement('div')
    const inner = document.createElement('p')
    box.append(inner)
    document.body.append(box)
    box.scrollTop = 40
    expect(canStartPull(inner, 0)).toBe(false)
  })
})
