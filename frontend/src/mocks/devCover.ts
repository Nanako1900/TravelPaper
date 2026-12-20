import type { Attachment } from '@/api/types'
import { db } from './db'
import { contentUrl } from './fixtures/sampleAttachments'
import { coverSvg, type CoverKind } from './fixtures/sampleCovers'
import { SAMPLE } from './fixtures/sampleTrip'
import { uuid } from './ids'

/**
 * Give the 示例之旅 a cover in `npm run dev`, to look at 今天's hero:
 *   localStorage.setItem('tp:mock-cover', 'bright')  // or 'dark', 'busy'
 * or `VITE_MOCK_COVER=dark npm run dev`. Remove the key for no cover (the default,
 * and what the tests use). The pictures are drawn, never real photos.
 */
export const COVER_STORAGE_KEY = 'tp:mock-cover'

const KINDS: readonly CoverKind[] = ['bright', 'dark', 'busy']

export function applyDevCover(raw: string | null): void {
  const kind = KINDS.find((k) => k === raw?.trim())
  const book = db.books[0]
  if (!kind || !book) return
  const id = uuid(0x7f0)
  const bytes = coverSvg(kind)
  const at = new Date(Date.now() - 6000 * 60_000).toISOString()
  const cover: Attachment = {
    id,
    book_id: book.id,
    version: 1,
    created_at: at,
    updated_at: at,
    updated_by_member_id: SAMPLE.members.me,
    role: 'photo',
    mime: 'image/svg+xml',
    size: bytes.length,
    filename: `cover-${kind}.svg`,
    taken_at: at,
    uploaded_by_member_id: SAMPLE.members.me,
    visibility: 'book',
    target: { type: 'book', id: book.id },
    photo: { origin: 'own', source_name: '阿树拍的', source_url: null, author: '阿树', license: '保留所有权利' },
    urls: { content: contentUrl(book.id, id, 'content'), thumb: contentUrl(book.id, id, 'thumb') },
  }
  db.attachments.push(cover)
  db.files.set(id, { bytes, mime: cover.mime })
  book.cover_photo_id = id
}
