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
    // A 提醒 that names only an item opens it as a subpage too (it then replaces itself with the item).
    expect(transitionKind(routes.today(B), routes.itemById(B, 'item-1'), null)).toBe('forward')
  })

  it('cross-fades between the five tabs, either way', () => {
    expect(transitionKind(routes.today(B), routes.ledger(B), null)).toBe('tab')
    expect(transitionKind(routes.ledger(B), routes.album(B), null)).toBe('tab')
    expect(transitionKind(routes.album(B), routes.book(B), true)).toBe('tab')
    expect(isTabRoot(routes.album(B))).toBe(true)
    expect(transitionKind(routes.ledger(B), routes.day(B, '2027-03-02'), null)).toBe('tab')
    expect(transitionKind(routes.book(B), routes.today(B), true)).toBe('tab')
  })

  it('slides only the day by date between days of the itinerary, also through history', () => {
    const [d1, d2, d3] = ['2027-03-02', '2027-03-03', '2027-03-04']
    expect(transitionKind(routes.day(B, d1), routes.day(B, d2), null)).toBe('day-forward')
    expect(transitionKind(routes.day(B, d3), routes.day(B, d1), null)).toBe('day-back')
    // Back in history to an earlier day, or forward to a later one: the dates decide.
    expect(transitionKind(routes.day(B, d2), routes.day(B, d1), true)).toBe('day-back')
    expect(transitionKind(routes.day(B, d1), routes.day(B, d2), false)).toBe('day-forward')
    expect(transitionKind(routes.today(B), routes.today(B), null)).toBeNull()
    // Another book's day is another book: a tab-like switch, not a day slide.
    expect(transitionKind(routes.day(B, d1), routes.day('book-2', d2), null)).toBe('forward')
  })

  it('pushes an item detail like a subpage on a phone, and only changes the right column on a wide screen', () => {
    const d = '2027-03-02'
    const day = routes.day(B, d)
    const item = routes.item(B, d, 'item-1')
    expect(transitionKind(day, item, null)).toBe('forward')
    expect(transitionKind(item, day, null)).toBe('back')
    expect(transitionKind(item, day, true)).toBe('back')
    expect(transitionKind(day, item, null, { wide: true })).toBe('panel')
    expect(transitionKind(item, routes.item(B, d, 'item-2'), null, { wide: true })).toBe('panel')
    expect(transitionKind(item, day, true, { wide: true })).toBe('panel')
    // From an item to another day on a wide screen: the day slides by date.
    expect(transitionKind(item, routes.day(B, '2027-03-01'), null, { wide: true })).toBe('day-back')
    // The 这一天怎么走 page is a subpage either way.
    expect(transitionKind(item, routes.route(B, d), null, { wide: true })).toBe('forward')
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
    expect(isTabRoot(routes.item(B, '2027-03-02', 'item-1'))).toBe(false)
  })
})
