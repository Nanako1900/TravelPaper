import { describe, expect, it } from 'vitest'
import { daySummary, db, viewBook } from './db'
import { captureState, compareStates, compareWithNow, stateAt } from './compare'
import { SAMPLE_HISTORY } from './fixtures/sampleHistory'
import { SAMPLE } from './fixtures/sampleTrip'
import { uuid } from './ids'

/** The mock's history is computed from data: these pin the rules the pages rely on. */
describe('mock snapshots and comparisons', () => {
  const book = () => db.books[0]!

  it('rebuilds a version by undoing every later change set', () => {
    const final = db.snapshots.find((s) => s.id === SAMPLE_HISTORY.snapshots.final)!
    const then = stateAt(db, SAMPLE.bookId, final.created_at)
    expect(then.legs.some((l) => l.id === uuid(0x304))).toBe(false) // added later by 小禾's AI
    expect(then.items.find((i) => i.id === uuid(0x207))?.time).toEqual({ kind: 'exact', start: '14:00' })
    expect(db.snapshotContents.get(final.id)).toEqual(then)
  })

  it('counts the 定稿 drift for the book and for each day', () => {
    const base = viewBook(book()).baseline
    expect(base).toMatchObject({ changes_since: 6, ai_changes_since: 5 })
    const drifts = [0, 1, 2, 3, 4].map((n) => {
      const date = new Date(Date.parse(`${book().start_date}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10)
      return daySummary(SAMPLE.bookId, date).drift
    })
    expect(drifts).toEqual([0, 1, 5, 0, 0])
  })

  it('names the change set behind each difference, and filters to AI ones', () => {
    const all = compareWithNow(db, SAMPLE.bookId, SAMPLE_HISTORY.snapshots.final, { viewer: SAMPLE.members.me })!
    const bamboo = all.sections.flatMap((s) => s.entries).find((e) => e.entity_id === uuid(0x207))
    expect(bamboo?.actor?.via).toBe('web')
    const ai = compareWithNow(db, SAMPLE.bookId, SAMPLE_HISTORY.snapshots.final, {
      viewer: SAMPLE.members.me,
      viaAiOnly: true,
    })!
    expect(ai.summary.total).toBe(6)
    expect(ai.sections.flatMap((s) => s.entries)).toHaveLength(5)
  })

  it('reports a change of date or order alone as a modify of those fields (the page calls it a move)', () => {
    const now = captureState(db, SAMPLE.bookId)
    const moved = structuredClone(now)
    const lunch = moved.items.find((i) => i.id === uuid(0x206))!
    lunch.date = book().end_date
    lunch.sort = 'z999'
    const diff = compareStates(
      db,
      SAMPLE.bookId,
      { content: now, at: null },
      { content: moved, at: null },
      {
        viewer: SAMPLE.members.me,
      },
    )
    const entry = diff.sections.flatMap((s) => s.entries)[0]
    expect(entry).toMatchObject({ kind: 'modify', entity: 'item', title: '市场午饭' })
    expect(entry && 'date' in entry).toBe(false)
    expect(entry?.fields.map((f) => f.name).sort()).toEqual(['date', 'sort'])
    expect(diff.sections[0]?.key).toBe(book().end_date)
  })

  it('never shows someone else’s personal expense', () => {
    const now = captureState(db, SAMPLE.bookId)
    const before = structuredClone(now)
    const personal = now.expenses.find((e) => e.split.mode === 'personal')!
    before.expenses = before.expenses.filter((e) => e.id !== personal.id)
    const payer = personal.payers[0]!.member_id
    const other = payer === SAMPLE.members.me ? SAMPLE.members.he : SAMPLE.members.me
    const side = (content: typeof now) => ({ content, at: null })
    const asOther = compareStates(db, SAMPLE.bookId, side(before), side(now), { viewer: other })
    const asPayer = compareStates(db, SAMPLE.bookId, side(before), side(now), { viewer: payer })
    expect(asOther.summary.total).toBe(0)
    expect(asPayer.summary.by_category.ledger).toBe(1)
  })
})
