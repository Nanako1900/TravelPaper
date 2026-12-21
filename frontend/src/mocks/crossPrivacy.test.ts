/**
 * Private things across features (attachments × 旅书 × trash × export): what
 * no single branch's tests covered. Someone else's personal expenses, inbox
 * and receipts of personal expenses stay out of every place they could leak.
 */
import { describe, expect, it } from 'vitest'
import type { PublicBook } from '@/api/book.types'
import type { Attachment, TrashEntry } from '@/api/types'
import { db, moveToTrash } from './db'
import { bookArchive, exportedAttachments } from './exportBook'
import { SAMPLE_ATTACHMENTS as A } from './fixtures/sampleAttachments'
import { SAMPLE_BOOK } from './fixtures/sampleBook'
import { SAMPLE } from './fixtures/sampleTrip'

const book = () => {
  const b = db.books.find((x) => x.id === SAMPLE.bookId)
  if (!b) throw new Error('fixture book')
  return b
}
const as = (member: string) => {
  book().me = member
}
const publicUrl = `http://localhost/api/v1/public/books/${SAMPLE_BOOK.shareToken}`
const fetchPublic = async () => (await (await fetch(publicUrl)).json()) as PublicBook
const publicPhoto = (id: string) => fetch(`${publicUrl}/photos/${id}`)
const share = () => {
  const s = db.shares.get(SAMPLE.bookId)
  if (!s) throw new Error('fixture share')
  return s
}
const coat = () => {
  const e = db.expenses.find((x) => x.id === db.attachments.find((a) => a.id === A.coatReceipt)?.target?.id)
  if (!e) throw new Error('fixture coat')
  return e
}

describe('the read-only link and pictures', () => {
  it('never shows a picture from elsewhere or an AI picture; serves only our own ones it shows', async () => {
    const photo = db.attachments.find((a) => a.id === A.day1Photo) as Attachment
    share().include = { stay_names: true, journals: false, ledger: true, tax_refunds: true }
    for (const origin of ['external', 'ai_generated'] as const) {
      photo.photo = { origin, source_name: '雾川观光协会', source_url: 'https://example.org/wuchuan' }
      const off = await fetchPublic()
      expect(off.days[0]?.photo).toBeNull()
      expect(JSON.stringify(off)).not.toContain(A.day1Photo)
      expect((await publicPhoto(A.day1Photo)).status).toBe(404)
    }

    photo.photo = { origin: 'own', source_name: '小禾', source_url: null }
    const on = await fetchPublic()
    expect(on.days[0]?.photo?.url).toBe(`/api/v1/public/books/${SAMPLE_BOOK.shareToken}/photos/${A.day1Photo}`)
    const res = await publicPhoto(A.day1Photo)
    expect(res.status).toBe(200)
    expect(res.headers.get('Content-Type')).toBe('image/png')
  })

  it('never serves a receipt, a voucher or anything in 待整理, whoever owns it', async () => {
    share().include = { stay_names: true, journals: false, ledger: true, tax_refunds: true }
    for (const id of [A.coatReceipt, A.lunchReceipt, A.hotelVoucher, A.trainPdf, A.inboxReceipt, A.heInbox]) {
      expect((await publicPhoto(id)).status).toBe(404)
    }
    const text = JSON.stringify(await fetchPublic())
    for (const id of [A.coatReceipt, A.lunchReceipt, A.hotelVoucher, A.trainPdf, A.inboxReceipt, A.heInbox]) {
      expect(text).not.toContain(id)
    }
  })

  it('hides a stay’s picture with its name, and stops serving pictures when the link is off', async () => {
    const stay = db.items.find((i) => i.book_id === SAMPLE.bookId && i.type === 'stay')
    if (!stay) throw new Error('fixture stay')
    const photo = db.attachments.find((a) => a.id === A.day1Photo) as Attachment
    db.attachments.push({
      ...photo,
      id: 'stay-photo',
      target: { type: 'item', id: stay.id },
      photo: { origin: 'own', source_name: '小禾', source_url: null },
    })
    db.files.set('stay-photo', db.files.get(A.day1Photo) ?? { bytes: new Uint8Array(), mime: 'image/png' })
    stay.cover_photo_id = 'stay-photo'

    share().include.stay_names = false
    const hidden = await fetchPublic()
    expect(hidden.days.flatMap((d) => d.items).find((i) => i.id === stay.id)?.photo).toBeNull()
    expect((await publicPhoto('stay-photo')).status).toBe(404)

    share().include.stay_names = true
    const shown = await fetchPublic()
    expect(shown.days.flatMap((d) => d.items).find((i) => i.id === stay.id)?.photo).not.toBeNull()
    expect((await publicPhoto('stay-photo')).status).toBe(200)

    share().enabled = false
    expect((await publicPhoto('stay-photo')).status).toBe(404)
  })
})

describe('the export', () => {
  it('carries my attachments and files, never someone else’s inbox or personal receipts', () => {
    const mine = exportedAttachments(book()).map((a) => a.id)
    expect(mine).toContain(A.coatReceipt)
    expect(mine).toContain(A.inboxReceipt)
    expect(mine).not.toContain(A.heInbox)
    const zip = new TextDecoder().decode(bookArchive(book()))
    expect(zip).toContain(`attachments/${A.trainPdf}-`)
    expect(zip).not.toContain(A.heInbox)

    as(SAMPLE.members.he)
    const his = exportedAttachments(book()).map((a) => a.id)
    expect(his).toContain(A.heInbox)
    expect(his).not.toContain(A.coatReceipt)
    expect(his).not.toContain(A.inboxReceipt)
    const theirs = new TextDecoder().decode(bookArchive(book()))
    expect(theirs).not.toContain(A.coatReceipt)
    expect(theirs).not.toContain(coat().id)
  })

  it('leaves out pictures from elsewhere and AI pictures, and every pointer to them', () => {
    // The day-1 picture (from a website) and the inn's picture (from its site) are not ours.
    const ids = exportedAttachments(book()).map((a) => a.id)
    expect(ids).not.toContain(A.day1Photo)
    expect(ids).not.toContain(A.innPhoto)
    expect(ids).toContain(A.innRoomPhoto)
    const zip = new TextDecoder().decode(bookArchive(book()))
    expect(zip).not.toContain(A.day1Photo)
    expect(zip).not.toContain(A.innPhoto)
    expect(zip).toContain(A.innRoomPhoto)
  })
})

describe('the trash', () => {
  const trash = async () =>
    (
      (await (await fetch(`http://localhost/api/v1/books/${SAMPLE.bookId}/trash`)).json()) as {
        items: TrashEntry[]
      }
    ).items

  it('keeps someone else’s deleted personal expense and its receipt out of my trash', async () => {
    const expense = coat()
    const receipt = db.attachments.find((a) => a.id === A.coatReceipt) as Attachment
    moveToTrash('attachments', receipt, SAMPLE.members.me)
    db.attachments = db.attachments.filter((a) => a.id !== receipt.id)
    moveToTrash('expenses', expense, SAMPLE.members.me)
    db.expenses = db.expenses.filter((e) => e.id !== expense.id)

    const mine = (await trash()).map((t) => t.entity_id)
    expect(mine).toEqual(expect.arrayContaining([expense.id, receipt.id]))

    as(SAMPLE.members.he)
    const his = (await trash()).map((t) => t.entity_id)
    expect(his).not.toContain(expense.id)
    expect(his).not.toContain(receipt.id)
    // Not by its deletion id either.
    const deletion = db.trash.find((t) => t.value.id === expense.id)
    const restore = await fetch(`http://localhost/api/v1/books/${SAMPLE.bookId}/trash/${deletion?.id}/restore`, {
      method: 'POST',
      headers: { 'X-TP-CSRF': SAMPLE.csrfToken },
    })
    expect(restore.status).toBe(404)
  })
})
