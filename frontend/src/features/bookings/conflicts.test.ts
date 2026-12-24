import { describe, expect, it } from 'vitest'
import type { BookingWrite } from '@/api/bookings'
import type { Booking } from '@/api/types'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { afterConflict, afterSaved, movedOn, toSend } from './conflicts'

const { he, me, tuan } = SAMPLE.members
const sim = db.bookings.find((b) => b.id === SAMPLE.bookings.sim) as Booking
const at = (version: number, by: string): Booking => ({ ...sim, version, updated_by_member_id: by })
const edit = (patch: Extract<BookingWrite, { kind: 'edit' }>['patch']): BookingWrite => ({ kind: 'edit', patch })
const title = afterConflict([], edit({ title: 'A' }), at(2, he), me)

describe('writes to a booking that wait for a choice', () => {
  it('edits wait as one, measured against the newest version', () => {
    const [both, ...rest] = afterConflict(title, edit({ note: 'B' }), at(3, he), me)
    expect(both).toMatchObject({ write: edit({ title: 'A', note: 'B' }), theirs: { version: 3 } })
    expect(rest).toEqual([])
  })

  it('another kind of write waits first in line, the edit after it', () => {
    const waiting = afterConflict(title, { kind: 'drop' }, at(2, he), me)
    expect(waiting.map((c) => c.action)).toEqual(['drop', 'edit'])
    expect(afterSaved(waiting, { kind: 'drop' }, at(2, he), at(3, me), me).map((c) => c.action)).toEqual(['edit'])
  })

  it('keeps who changed it first when I save something else on top', () => {
    expect(afterSaved(title, edit({ note: 'B' }), at(2, he), at(3, me), me)).toMatchObject([
      { by: he, theirs: { version: 3 } },
    ])
  })

  it('the last thing I asked for counts: what it sets no longer waits', () => {
    expect(afterSaved(title, edit({ title: 'C' }), at(2, he), at(3, me), me)).toEqual([])
    const assigned = afterConflict([], edit({ title: 'A', assignee_member_id: he }), at(2, he), me)
    expect(afterSaved(assigned, { kind: 'claim' }, at(2, he), at(3, me), me)).toMatchObject([
      { write: edit({ title: 'A' }) },
    ])
  })

  it('a delete leaves the edit waiting, for when it is taken back', () => {
    const waiting = afterConflict(title, { kind: 'delete' }, at(2, he), me)
    expect(afterSaved(waiting, { kind: 'delete' }, at(2, he), at(2, he), me)).toEqual(title)
  })

  it('what they changed since I was asked stays unseen, whether my other write was saved or refused', () => {
    const held = afterSaved(title, { kind: 'claim' }, at(3, tuan), at(4, me), me)
    expect(held).toMatchObject([{ theirs: { version: 2 }, by: he }])
    // Asked again: about 团团's, though the last write is mine.
    expect(afterConflict(held, edit({ title: 'A' }), at(4, me), me)).toMatchObject([
      { theirs: { version: 4 }, by: tuan },
    ])
    expect(afterConflict(title, { kind: 'claim' }, at(3, he), me)).toMatchObject([
      { action: 'claim', theirs: { version: 3 } },
      { action: 'edit', theirs: { version: 2 } },
    ])
    expect(movedOn(title, at(3, he), at(4, me), me)).toMatchObject([{ theirs: { version: 2 } }])
    expect(movedOn(title, at(2, he), at(3, me), me)).toMatchObject([{ theirs: { version: 3 } }])
  })

  describe('标为已订: only what the later write sets no longer waits', () => {
    const paid = { amount: 200, currency: 'JPY' }
    const booked = (version: number, more: Partial<Booking> = {}): Booking => ({
      ...at(version, me),
      status: 'booked',
      paid: { amount: 300, currency: 'JPY' },
      ...more,
    })
    const mark = (body: object): BookingWrite => ({ kind: 'mark-booked', body })
    const waiting = afterConflict([], mark({ paid, confirmation_no: 'A-1', record_expense: true }), at(2, he), me)
    const left = (w: BookingWrite, saved: Booking) => afterSaved(waiting, w, at(2, he), saved, me).map((c) => c.write)

    it('an edit of the amount leaves the number and 记到账本', () => {
      expect(left(edit({ paid: booked(3).paid }), booked(3))).toEqual([
        mark({ confirmation_no: 'A-1', record_expense: true }),
      ])
    })

    it('标为已订 again leaves what the second one did not fill in, but 记到账本 is as it was left there', () => {
      const again = { paid: booked(3).paid }
      expect(left(mark(again), booked(3))).toEqual([mark({ confirmation_no: 'A-1' })])
      const [both, ...rest] = afterConflict(waiting, mark(again), at(3, he), me)
      expect(both?.write).toEqual(mark({ ...again, confirmation_no: 'A-1' }))
      expect(rest).toEqual([])
      const off = afterConflict([], mark({ paid, confirmation_no: 'A-1' }), at(2, he), me)
      expect(afterConflict(off, mark({ ...again, record_expense: true }), at(3, he), me)[0]?.write).toEqual(
        mark({ ...again, confirmation_no: 'A-1', record_expense: true }),
      )
    })

    it('does not record twice, nor without an amount', () => {
      const both = mark({ confirmation_no: 'A-1', record_expense: true })
      expect(toSend(both, booked(3))).toEqual(both)
      expect(toSend(both, booked(3, { expense_id: 'e1' }))).toEqual(mark({ confirmation_no: 'A-1' }))
      expect(toSend(both, booked(3, { paid: null }))).toEqual(mark({ confirmation_no: 'A-1' }))
    })

    it('不用了 takes back 已订, the amount and the number wait as an edit', () => {
      expect(left({ kind: 'drop' }, { ...at(3, me), status: 'dropped' })).toEqual([
        edit({ paid, confirmation_no: 'A-1' }),
      ])
    })

    it('stops waiting when nothing is left of it', () => {
      const only = afterConflict([], mark({ paid }), at(2, he), me)
      expect(afterSaved(only, edit({ paid: booked(3).paid }), at(2, he), booked(3), me)).toEqual([])
      const recorded = afterConflict([], mark({ paid, record_expense: true }), at(2, he), me)
      expect(
        afterSaved(recorded, edit({ paid: booked(3).paid }), at(2, he), booked(3, { expense_id: 'e1' }), me),
      ).toEqual([])
    })
  })
})
