import { describe, expect, it } from 'vitest'
import { isTabRoot, transitionKind } from './pagePlaces'
import { routes } from './paths'

const B = 'book-1'

describe('page transitions: which way a move goes', () => {
  it('slides forward into a page under a tab, and back out of it', () => {
    expect(transitionKind(routes.today(B), routes.activity(B), null)).toBe('forward')
    expect(transitionKind(routes.activity(B), routes.today(B), null)).toBe('back')
    expect(transitionKind(routes.day(B, '2027-03-02'), routes.route(B, '2027-03-02'), null)).toBe('forward')
    expect(transitionKind(routes.home(), routes.today(B), null)).toBe('forward')
    expect(transitionKind(routes.today(B), routes.home(), null)).toBe('back')
  })

  it('cross-fades between the four tabs, either way', () => {
    expect(transitionKind(routes.today(B), routes.ledger(B), null)).toBe('tab')
    expect(transitionKind(routes.ledger(B), routes.day(B, '2027-03-02'), null)).toBe('tab')
    expect(transitionKind(routes.book(B), routes.today(B), true)).toBe('tab')
  })

  it('leaves moving between days to the itinerary itself', () => {
    expect(transitionKind(routes.day(B, '2027-03-02'), routes.day(B, '2027-03-03'), null)).toBeNull()
    expect(transitionKind(routes.today(B), routes.today(B), null)).toBeNull()
  })

  it('follows the browser history for back and forward, whatever the depth', () => {
    expect(transitionKind(routes.today(B), routes.activity(B), true)).toBe('back')
    expect(transitionKind(routes.activity(B), routes.today(B), false)).toBe('forward')
    expect(transitionKind(routes.activity(B), routes.history(B), true)).toBe('back')
  })

  it('knows the pages whose scroll position is kept per path', () => {
    expect(isTabRoot(routes.home())).toBe(true)
    expect(isTabRoot(routes.today(B))).toBe(true)
    expect(isTabRoot(routes.day(B, '2027-03-02'))).toBe(true)
    expect(isTabRoot(routes.ledger(B))).toBe(true)
    expect(isTabRoot(routes.book(B))).toBe(true)
    expect(isTabRoot(routes.bookings(B))).toBe(false)
    expect(isTabRoot(routes.route(B, '2027-03-02'))).toBe(false)
  })
})
