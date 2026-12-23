import { describe, expect, it } from 'vitest'
import type { BookingWrite } from '@/api/bookings'
import type { Booking } from '@/api/types'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { afterConflict, afterSaved } from './conflicts'

const { he, me } = SAMPLE.members
const sim = db.bookings.find((b) => b.id === SAMPLE.bookings.sim) as Booking
const at = (version: number, by: string): Booking => ({ ...sim, version, updated_by_member_id: by })
const edit = (patch: Extract<BookingWrite, { kind: 'edit' }>['patch']): BookingWrite => ({ kind: 'edit', patch })
const title = afterConflict([], edit({ title: 'A' }), at(2, he))

describe('writes to a booking that wait for a choice', () => {
  it('edits wait as one, measured against the newest version', () => {
    const [both, ...rest] = afterConflict(title, edit({ note: 'B' }), at(3, he))
    expect(both).toMatchObject({ write: edit({ title: 'A', note: 'B' }), theirs: { version: 3 } })
    expect(rest).toEqual([])
  })

  it('another kind of write waits first in line, the edit after it', () => {
    const waiting = afterConflict(title, { kind: 'drop' }, at(2, he))
    expect(waiting.map((c) => c.action)).toEqual(['drop', 'edit'])
    expect(afterSaved(waiting, { kind: 'drop' }, at(3, me)).map((c) => c.action)).toEqual(['edit'])
  })

  it('keeps who changed it first when I save something else on top', () => {
    expect(afterSaved(title, edit({ note: 'B' }), at(3, me))).toMatchObject([{ by: he, theirs: { version: 3 } }])
  })

  it('the last thing I asked for counts: what it sets no longer waits', () => {
    expect(afterSaved(title, edit({ title: 'C' }), at(3, me))).toEqual([])
    const assigned = afterConflict([], edit({ title: 'A', assignee_member_id: he }), at(2, he))
    expect(afterSaved(assigned, { kind: 'claim' }, at(3, me))).toMatchObject([{ write: edit({ title: 'A' }) }])
    expect(afterSaved(title, { kind: 'delete' }, null)).toEqual([])
  })
})
