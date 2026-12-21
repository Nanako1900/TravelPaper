/**
 * 示例之旅 attachments (milestone 4). Every file is a tiny generated
 * placeholder — a few-pixel PNG or a blank one-page PDF — never a real photo
 * or receipt. Ids 0x7xx.
 */
import type { Attachment, AttachmentRole, Id } from '@/api/types'
import { uuid } from '../ids'
import { SAMPLE_CANDIDATES } from './sampleCandidates'
import { placeSvg } from './sampleCovers'
import { SAMPLE } from './sampleTrip'

export interface StoredFile {
  bytes: Uint8Array
  mime: string
}

function fromBase64(b64: string): Uint8Array {
  const bin = atob(b64)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

/** Three generated placeholders: a striped "receipt", a "screenshot", a two-tone "photo". */
export const PLACEHOLDER = {
  receipt: fromBase64(
    'iVBORw0KGgoAAAANSUhEUgAAAAYAAAAKCAIAAAAYbLhkAAAAGklEQVR42mP49f0dGmIA4hMnDsMRVGgwqgIATJqhVdzAkuEAAAAASUVORK5CYII=',
  ),
  screen: fromBase64(
    'iVBORw0KGgoAAAANSUhEUgAAAAYAAAAKCAIAAAAYbLhkAAAAIElEQVR42mOQ9buBhhiwCL399B8NMWzZdwkNYVNFW40AHwyN8TjTW6cAAAAASUVORK5CYII=',
  ),
  photo: fromBase64(
    'iVBORw0KGgoAAAANSUhEUgAAAAgAAAAGCAIAAABxZ0isAAAANUlEQVR42mOYtu8ZVsSw4PAzrIhh1YlnWBFDQE9UVE9USk9UXk9URU9UU09UT0/UtJ4o0iUArp5XMReS5XIAAAAASUVORK5CYII=',
  ),
  /** Drawn 配图 for the item detail (sampleCovers.ts), never real photos. */
  inn: placeSvg('inn'),
  room: placeSvg('room'),
  museum: placeSvg('museum'),
  /** A blank one-page PDF. */
  pdf: new TextEncoder().encode(
    '%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n' +
      '3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 280]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n',
  ),
}

export const SAMPLE_ATTACHMENTS = {
  inboxReceipt: uuid(0x701),
  inboxScreenshot: uuid(0x702),
  /** 小禾's own inbox: 阿树 must never see it. */
  heInbox: uuid(0x703),
  lunchReceipt: uuid(0x704),
  /** On 阿树's personal coat: private to 阿树. */
  coatReceipt: uuid(0x705),
  hotelVoucher: uuid(0x706),
  trainPdf: uuid(0x707),
  day1Photo: uuid(0x708),
  /** The item detail: two 配图 of 河畔旅舍, one of the museum, and its ticket screenshot. */
  innPhoto: uuid(0x709),
  innRoomPhoto: uuid(0x70a),
  museumPhoto: uuid(0x70b),
  museumTicket: uuid(0x70c),
} as const

const item = (n: number) => uuid(0x200 + n)

interface Seed {
  id: Id
  role: AttachmentRole
  file: keyof typeof PLACEHOLDER
  filename: string
  by: Id
  minutesAgo: number
  target: Attachment['target']
  photo?: Attachment['photo']
}

function seeds(firstDay: string): Seed[] {
  const { me, he } = SAMPLE.members
  return [
    {
      id: SAMPLE_ATTACHMENTS.inboxReceipt,
      role: 'inbox',
      file: 'receipt',
      filename: 'IMG_0412.png',
      by: me,
      minutesAgo: 40,
      target: null,
    },
    {
      id: SAMPLE_ATTACHMENTS.inboxScreenshot,
      role: 'inbox',
      file: 'screen',
      filename: '订单截图.png',
      by: me,
      minutesAgo: 300,
      target: null,
    },
    {
      id: SAMPLE_ATTACHMENTS.heInbox,
      role: 'inbox',
      file: 'receipt',
      filename: 'IMG_7781.png',
      by: he,
      minutesAgo: 20,
      target: null,
    },
    {
      id: SAMPLE_ATTACHMENTS.lunchReceipt,
      role: 'receipt',
      file: 'receipt',
      filename: '早市小票.png',
      by: he,
      minutesAgo: 900,
      target: { type: 'expense', id: uuid(0x803) },
    },
    {
      id: SAMPLE_ATTACHMENTS.coatReceipt,
      role: 'receipt',
      file: 'receipt',
      filename: '百货小票.png',
      by: me,
      minutesAgo: 800,
      target: { type: 'expense', id: uuid(0x808) },
    },
    {
      id: SAMPLE_ATTACHMENTS.hotelVoucher,
      role: 'voucher',
      file: 'screen',
      filename: '河畔旅舍订单.png',
      by: he,
      minutesAgo: 3000,
      target: { type: 'booking', id: SAMPLE.bookings.hotelA },
    },
    {
      id: SAMPLE_ATTACHMENTS.trainPdf,
      role: 'voucher',
      file: 'pdf',
      filename: '特急车票.pdf',
      by: me,
      minutesAgo: 2000,
      target: { type: 'item', id: item(10) },
    },
    {
      id: SAMPLE_ATTACHMENTS.day1Photo,
      role: 'photo',
      file: 'photo',
      filename: 'wuchuan.png',
      by: he,
      minutesAgo: 5000,
      target: { type: 'day', id: firstDay },
      photo: {
        source_name: '雾川观光协会',
        source_url: 'https://example.org/wuchuan',
        origin: 'external',
      },
    },
    ...detailSeeds(),
  ]
}

/** What the item detail shows in the 示例之旅: pictures of the inn and the museum, the museum ticket. */
function detailSeeds(): Seed[] {
  const { me, he } = SAMPLE.members
  const own = (by: string): Attachment['photo'] => ({ source_name: by, source_url: null, origin: 'own' })
  return [
    {
      id: SAMPLE_ATTACHMENTS.innPhoto,
      role: 'photo',
      file: 'inn',
      filename: 'riverside-inn.svg',
      by: he,
      minutesAgo: 4800,
      target: { type: 'item', id: item(2) },
      photo: {
        source_name: '河畔旅舍',
        source_url: 'https://example.org/riverside-inn',
        origin: 'external',
      },
    },
    {
      id: SAMPLE_ATTACHMENTS.innRoomPhoto,
      role: 'photo',
      file: 'room',
      filename: 'riverside-room.svg',
      by: he,
      minutesAgo: 4700,
      target: { type: 'item', id: item(2) },
      photo: own('小禾'),
    },
    {
      id: SAMPLE_ATTACHMENTS.museumPhoto,
      role: 'photo',
      file: 'museum',
      filename: 'museum-hall.svg',
      by: me,
      minutesAgo: 4600,
      target: { type: 'item', id: item(5) },
      photo: own('阿树'),
    },
    {
      id: SAMPLE_CANDIDATES.cabinPhoto,
      role: 'photo',
      file: 'room',
      filename: 'lakeside-cabin.svg',
      by: he,
      minutesAgo: 4400,
      target: { type: 'candidate', id: SAMPLE_CANDIDATES.cabin },
      photo: own('小禾'),
    },
    {
      id: SAMPLE_CANDIDATES.starInnPhoto,
      role: 'photo',
      file: 'inn',
      filename: 'starlight-inn.svg',
      by: me,
      minutesAgo: 4300,
      target: { type: 'candidate', id: SAMPLE_CANDIDATES.starInn },
      photo: { source_name: '星光旅店官网', source_url: 'https://example.org/starlight-inn', origin: 'external' },
    },
    {
      id: SAMPLE_ATTACHMENTS.museumTicket,
      role: 'voucher',
      file: 'screen',
      filename: '博物馆门票.png',
      by: he,
      minutesAgo: 2500,
      target: { type: 'item', id: item(5) },
    },
  ]
}

const MIME: Record<keyof typeof PLACEHOLDER, string> = {
  receipt: 'image/png',
  screen: 'image/png',
  photo: 'image/png',
  inn: 'image/svg+xml',
  room: 'image/svg+xml',
  museum: 'image/svg+xml',
  pdf: 'application/pdf',
}

export function contentUrl(bookId: Id, id: Id, kind: 'content' | 'thumb'): string {
  return `/api/v1/books/${bookId}/attachments/${id}/${kind}`
}

export function buildSampleAttachments(firstDay: string, now: Date) {
  const files = new Map<Id, StoredFile>()
  const attachments = seeds(firstDay).map((s): Attachment => {
    const at = new Date(now.getTime() - s.minutesAgo * 60_000).toISOString()
    const bytes = PLACEHOLDER[s.file]
    files.set(s.id, { bytes, mime: MIME[s.file] })
    return {
      id: s.id,
      book_id: SAMPLE.bookId,
      version: 1,
      created_at: at,
      updated_at: at,
      updated_by_member_id: s.by,
      role: s.role,
      mime: MIME[s.file],
      size: bytes.length,
      filename: s.filename,
      taken_at: at,
      uploaded_by_member_id: s.by,
      visibility: s.role === 'inbox' || s.id === SAMPLE_ATTACHMENTS.coatReceipt ? 'private' : 'book',
      target: s.target,
      photo: s.photo ?? null,
      urls: { content: contentUrl(SAMPLE.bookId, s.id, 'content'), thumb: contentUrl(SAMPLE.bookId, s.id, 'thumb') },
    }
  })
  return { attachments, files }
}
