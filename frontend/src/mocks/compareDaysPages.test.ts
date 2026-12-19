/**
 * After the merge a book also has days' own fields (f-today records day
 * operations) and pages (f-book): a comparison shows them and a restore puts
 * them back, each as an ordinary change set.
 */
import { describe, expect, it } from 'vitest'
import { compareWithNow } from './compare'
import { bumped, commit, dayRecord, daySummary, db } from './db'
import { SAMPLE_HISTORY } from './fixtures/sampleHistory'
import { SAMPLE } from './fixtures/sampleTrip'
import { findSnapshot, restoreEntries, restoreSnapshot } from './history'

const me = SAMPLE.members.me
const book = () => db.books.find((b) => b.id === SAMPLE.bookId)!
const final = () => findSnapshot(SAMPLE.bookId, SAMPLE_HISTORY.snapshots.final)!
const entries = () => compareWithNow(db, SAMPLE.bookId, final().id, { viewer: me })!.sections.flatMap((s) => s.entries)

function renameDay(date: string, city: string) {
  const before = dayRecord(SAMPLE.bookId, date)
  commit(SAMPLE.bookId, [
    { collection: 'days', id: before.id, action: 'update', before, after: bumped(before, { city }, me) },
  ])
}

function retitlePage(title: string) {
  const page = db.pages.find((p) => p.book_id === SAMPLE.bookId)!
  commit(SAMPLE.bookId, [
    { collection: 'pages', id: page.id, action: 'update', before: page, after: bumped(page, { title }, me) },
  ])
  return page
}

describe('comparing and restoring days and pages', () => {
  it('shows a day’s own change in that day’s section, and a page’s in 页面', () => {
    const date = book().start_date
    const total = entries().length
    const was = daySummary(SAMPLE.bookId, date).city
    renameDay(date, '星原')
    const page = retitlePage('改过的标题')
    const now = entries()
    expect(now).toHaveLength(total + 2)
    const day = now.find((e) => e.id === `day:${date}`)
    expect(day).toMatchObject({ entity: 'day', entity_id: null, date, kind: 'modify' })
    expect(day?.fields).toEqual([{ name: 'city', before: was, after: '星原' }])
    expect(now.find((e) => e.id === `page:${page.id}`)).toMatchObject({
      entity: 'page',
      kind: 'modify',
      title: '改过的标题',
    })
    expect(daySummary(SAMPLE.bookId, date).drift).toBeGreaterThan(0)
  })

  it('restores one day and one page as they were in the 定稿', () => {
    const date = book().start_date
    const was = daySummary(SAMPLE.bookId, date).city
    renameDay(date, '星原')
    const page = retitlePage('改过的标题')
    const old = structuredClone(final())
    const wanted = entries()
      .filter((e) => e.id === `day:${date}` || e.id === `page:${page.id}`)
      .map((e) => ({ id: e.id, version: e.now_version }))
    const { changeSetId, results } = restoreEntries(book(), old, wanted, me)
    expect(results.map((r) => r.outcome)).toEqual(['restored', 'restored'])
    expect(changeSetId).not.toBeNull()
    expect(daySummary(SAMPLE.bookId, date).city).toBe(was)
    expect(db.pages.find((p) => p.id === page.id)?.title).not.toBe('改过的标题')
  })

  it('a whole-version restore of 行程 and 页面 covers days and pages', () => {
    const date = book().start_date
    renameDay(date, '星原')
    retitlePage('改过的标题')
    restoreSnapshot(book(), final(), ['itinerary', 'pages'], me)
    expect(entries().filter((e) => e.entity === 'day' || e.entity === 'page')).toEqual([])
  })
})
