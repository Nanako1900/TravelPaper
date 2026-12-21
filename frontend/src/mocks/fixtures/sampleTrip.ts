/**
 * 示例之旅 — the one fictional trip used by dev and tests (ui.md §9).
 * Two invented cities (雾川, 星原), three invented people, one of them
 * (团团) not yet claimed. Nothing here is a real trip, place, order or person.
 *
 * Dates are relative to "today" so the book is always before departure:
 * day 1 is `today + 9`. Tests pass a fixed `today`.
 */
import type { Booking, DayCheck, Item, ItemTime, ItemType, Leg, Member, Snapshot } from '@/api/types'
import { addDays } from '@/lib/time'
import { uuid } from '../ids'
import { addSampleCandidates } from './sampleCandidates'
import { extraChangeSets, type StoredChangeSet } from './sampleChanges'

export const SAMPLE = {
  bookId: uuid(0x1),
  csrfToken: 'mock-csrf-token',
  inviteToken: 'sample-invite-token',
  members: { me: uuid(0x101), he: uuid(0x102), tuan: uuid(0x103) },
  bookings: {
    hotelA: uuid(0x401),
    museum: uuid(0x402),
    train: uuid(0x403),
    hotelB: uuid(0x404),
    workshop: uuid(0x405),
    dinner: uuid(0x406),
    sim: uuid(0x407),
  },
  /** Claiming this one races with 小禾 and returns a version conflict once. */
  raceBookingId: uuid(0x405),
  userId: uuid(0x9001),
} as const

export const TIMEZONE = 'Asia/Tokyo'
export const DAYS_UNTIL_START = 9
const TRIP_DAYS = 5

export interface SampleTrip {
  startDate: string
  endDate: string
  members: Member[]
  days: { date: string; city: string; title: string; drift: number }[]
  items: Item[]
  legs: Leg[]
  bookings: Booking[]
  checks: Record<string, DayCheck[]>
  changeSets: StoredChangeSet[]
  snapshots: Snapshot[]
}

function stamp(now: Date, minutesAgo: number): string {
  return new Date(now.getTime() - minutesAgo * 60_000).toISOString()
}

const exact = (start: string): ItemTime => ({ kind: 'exact', start })
const range = (start: string, end: string): ItemTime => ({ kind: 'range', start, end })
const period = (label: string): ItemTime => ({ kind: 'period', label })

interface ItemSeed {
  n: number
  day: number
  time: ItemTime
  title: string
  type: ItemType
  note?: string
  place?: string
  booking?: boolean
  highlight?: boolean
  stayNights?: number
  /** For the item detail: a fictional address, links and the stay's confirmation number. */
  address?: string
  links?: Item['links']
  confirmation?: string
}

const ITEM_SEEDS: ItemSeed[] = [
  { n: 1, day: 0, time: exact('14:30'), title: '到雾川站', type: 'transport', note: '出站后走东口' },
  {
    n: 2,
    day: 0,
    time: exact('15:30'),
    title: '入住河畔旅舍',
    type: 'stay',
    place: '河畔旅舍',
    booking: true,
    stayNights: 2,
    note: '前台在二楼，到了按铃。\n\n晚上 22:00 以后大门要用房卡开。',
    address: '雾川市河畔町 2-8',
    links: [{ label: '旅舍主页', url: 'https://example.org/riverside-inn' }],
    confirmation: 'RS-2048',
  },
  { n: 3, day: 0, time: exact('17:00'), title: '老街散步', type: 'sight', place: '雾川老街' },
  {
    n: 4,
    day: 0,
    time: exact('19:00'),
    title: '河边晚饭',
    type: 'food',
    note: '小店只有 12 个座位',
    place: '河边食堂',
    booking: true,
  },
  {
    n: 5,
    day: 1,
    time: period('上午'),
    title: '雾川博物馆',
    type: 'sight',
    place: '雾川博物馆',
    booking: true,
    highlight: true,
    note: '门票扫码入场，二楼的雾川古地图值得慢慢看。',
    address: '雾川市本町 1-1',
  },
  { n: 6, day: 1, time: range('12:00', '13:00'), title: '市场午饭', type: 'food', place: '雾川早市' },
  { n: 7, day: 1, time: exact('14:30'), title: '竹林步道', type: 'sight', note: '穿好走的鞋', place: '竹林步道入口' },
  {
    n: 8,
    day: 1,
    time: exact('18:00'),
    title: '泡温泉',
    type: 'other',
    place: '雾川汤屋',
    note: [
      '汤屋 17:00 以后人少，先去前台换手环。',
      '毛巾要另外买，一条 300 円，带自己的也可以。',
      '露天池在二楼，男女每天交换，今天女汤是露天的那边。',
      '泡完别马上出门，休息室有免费的麦茶，坐十分钟再走。',
      '回旅舍的末班巴士 21:10，错过就叫车，大约 15 分钟。',
    ].join('\n\n'),
  },
  { n: 21, day: 1, time: period('中午'), title: '雾川拉面', type: 'food', place: '早市拉面摊' },
  { n: 9, day: 2, time: exact('10:00'), title: '退房，寄存行李', type: 'stay' },
  { n: 10, day: 2, time: exact('11:12'), title: '雾川 → 星原 特急', type: 'transport', booking: true },
  {
    n: 11,
    day: 2,
    time: exact('14:00'),
    title: '入住星原山庄',
    type: 'stay',
    place: '星原山庄',
    booking: true,
    stayNights: 2,
  },
  {
    n: 12,
    day: 2,
    time: exact('16:00'),
    title: '星原展望台看日落',
    type: 'sight',
    place: '星原展望台',
    highlight: true,
  },
  { n: 13, day: 3, time: period('上午'), title: '湖边骑车', type: 'sight', note: '租车点 9 点开门', place: '星原湖' },
  { n: 14, day: 3, time: exact('12:30'), title: '荞麦面午饭', type: 'food', place: '湖畔面馆' },
  {
    n: 15,
    day: 3,
    time: period('下午'),
    title: '手作工坊',
    type: 'shop',
    note: '做一只小陶杯',
    place: '星原工坊',
    booking: true,
  },
  { n: 16, day: 3, time: exact('19:30'), title: '看星星', type: 'other', note: '带件厚外套' },
  { n: 17, day: 4, time: exact('08:30'), title: '早市', type: 'food', place: '星原早市' },
  { n: 18, day: 4, time: exact('11:00'), title: '退房', type: 'stay' },
  { n: 19, day: 4, time: period('下午'), title: '买点心带回家', type: 'shop' },
  { n: 20, day: 4, time: exact('16:05'), title: '星原站坐车回家', type: 'transport' },
]

function buildItem(seed: ItemSeed, start: string, bookId: string, now: Date): Item {
  const date = addDays(start, seed.day)
  const isTrain = seed.n === 10
  return {
    id: uuid(0x200 + seed.n),
    book_id: bookId,
    version: 1,
    created_at: stamp(now, 6000),
    updated_at: stamp(now, 3000),
    updated_by_member_id: SAMPLE.members.he,
    date,
    sort: `a${String(seed.n).padStart(3, '0')}`,
    time: seed.time,
    title: seed.title,
    type: seed.type,
    note: seed.note ?? null,
    links: seed.links ?? [],
    place: seed.place
      ? {
          name: seed.place,
          address: seed.address ?? null,
          maps_url: `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(seed.place)}`,
        }
      : null,
    estimate: seed.n === 11 ? { min: 42000, max: 48000, currency: 'JPY' } : null,
    estimate_per_person: false,
    participant_ids: seed.n === 15 ? [SAMPLE.members.me, SAMPLE.members.tuan] : [],
    needs_booking: seed.booking ?? false,
    highlight: seed.highlight ?? false,
    transport: isTrain
      ? {
          from: '雾川',
          to: '星原',
          service: '特急',
          number: '星风 3 号',
          depart_time: '11:12',
          arrive_time: '13:20',
          seat_class: '指定席',
          pax: 3,
          fare: { amount: 4800, currency: 'JPY' },
          booking_rule: null,
          reservation_no: null,
          seats: null,
          pickup: null,
        }
      : null,
    stay: seed.stayNights
      ? {
          check_in_date: date,
          check_out_date: addDays(date, seed.stayNights),
          check_in_time: '15:00',
          check_out_time: '11:00',
          room: '三人间',
          guests: 3,
          confirmation_no: seed.confirmation ?? null,
        }
      : null,
    cover_photo_id: null,
    booking_id: null,
    attachment_ids: [],
  }
}

function buildMembers(bookId: string, now: Date): Member[] {
  const base = {
    book_id: bookId,
    version: 1,
    created_at: stamp(now, 9000),
    updated_at: stamp(now, 9000),
    updated_by_member_id: SAMPLE.members.me,
    status: 'active' as const,
    avatar_url: null,
  }
  return [
    { ...base, id: SAMPLE.members.me, name: '阿树', claimed: true, color: 0, order: 1 },
    { ...base, id: SAMPLE.members.he, name: '小禾', claimed: true, color: 1, order: 2 },
    { ...base, id: SAMPLE.members.tuan, name: '团团', claimed: false, color: 2, order: 3 },
  ]
}

interface BookingSeed {
  id: string
  title: string
  item: number | null
  assignee: string | null
  status: Booking['status']
  dueInDays?: number
  paid?: number
  note?: string
}

function buildBookings(bookId: string, start: string, now: Date): Booking[] {
  const m = SAMPLE.members
  const seeds: BookingSeed[] = [
    { id: SAMPLE.bookings.hotelA, title: '河畔旅舍 2 晚', item: 2, assignee: m.he, status: 'booked', paid: 36000 },
    { id: SAMPLE.bookings.museum, title: '雾川博物馆门票', item: 5, assignee: m.he, status: 'booked', paid: 4500 },
    {
      id: SAMPLE.bookings.train,
      title: '雾川到星原的特急',
      item: 10,
      assignee: m.me,
      status: 'todo',
      dueInDays: -3,
      note: '对号座，一个月前开售',
    },
    { id: SAMPLE.bookings.hotelB, title: '星原山庄 2 晚', item: 11, assignee: null, status: 'todo', dueInDays: -6 },
    {
      id: SAMPLE.bookings.workshop,
      title: '星原手作工坊',
      item: 15,
      assignee: null,
      status: 'todo',
      dueInDays: -2,
      note: '两个人去',
    },
    { id: SAMPLE.bookings.dinner, title: '河边食堂订位', item: 4, assignee: m.tuan, status: 'todo', dueInDays: -1 },
    { id: SAMPLE.bookings.sim, title: '办电话卡', item: null, assignee: null, status: 'todo', dueInDays: -1 },
  ]
  return seeds.map((s) => ({
    id: s.id,
    book_id: bookId,
    version: 1,
    created_at: stamp(now, 6000),
    updated_at: stamp(now, 3000),
    updated_by_member_id: SAMPLE.members.he,
    title: s.title,
    item_id: s.item === null ? null : uuid(0x200 + s.item),
    assignee_member_id: s.assignee,
    due_date: s.dueInDays === undefined ? null : addDays(start, s.dueInDays),
    status: s.status,
    paid: s.paid ? { amount: s.paid, currency: 'JPY' } : null,
    free_cancel_until: s.id === SAMPLE.bookings.hotelB ? addDays(start, -2) : null,
    confirmation_no: s.status === 'booked' ? 'SAMPLE-0001' : null,
    note: s.note ?? null,
    expense_id: null,
  }))
}

function buildLegs(bookId: string, start: string, now: Date): Leg[] {
  const leg = (
    n: number,
    day: number,
    from: number | null,
    to: number | null,
    mode: Leg['mode'],
    minutes: number,
    note: string | null,
  ): Leg => ({
    id: uuid(0x300 + n),
    book_id: bookId,
    version: 1,
    created_at: stamp(now, 5000),
    updated_at: stamp(now, 5000),
    updated_by_member_id: SAMPLE.members.he,
    date: addDays(start, day),
    from_item_id: from === null ? null : uuid(0x200 + from),
    to_item_id: to === null ? null : uuid(0x200 + to),
    mode,
    minutes,
    cost: mode === 'bus' ? { amount: 600, currency: 'JPY' } : null,
    cost_per_person: mode === 'bus',
    note,
    maps_url: 'https://www.google.com/maps/dir/?api=1&travelmode=transit',
  })
  return [
    leg(1, 0, 1, 2, 'walk', 10, null),
    leg(2, 0, 2, 3, 'walk', 15, '沿河往北'),
    leg(3, 0, 3, 4, 'walk', 8, null),
    leg(4, 2, 9, 10, 'taxi', 12, null),
    leg(5, 2, 10, 11, 'bus', 35, '星原站 2 号站台，坐往山庄的巴士'),
  ]
}

function buildHistory(bookId: string, now: Date): { changeSets: StoredChangeSet[]; snapshots: Snapshot[] } {
  const m = SAMPLE.members
  const changeSets: StoredChangeSet[] = [
    {
      id: uuid(0x501),
      book_id: bookId,
      created_at: stamp(now, 600),
      actor: { member_id: m.he, via: 'mcp', ai_connection_id: uuid(0x701), client_name: 'Claude' },
      summary: '给第 3 天写了每段怎么走',
      status: 'applied',
      op_count: 5,
      pre_snapshot_id: uuid(0x602),
    },
    {
      id: uuid(0x502),
      book_id: bookId,
      created_at: stamp(now, 240),
      actor: { member_id: m.me, via: 'web', ai_connection_id: null, client_name: null },
      summary: '改了竹林步道的时间',
      status: 'applied',
      op_count: 1,
      pre_snapshot_id: null,
    },
    ...extraChangeSets(bookId, now, m),
  ]
  const snapshots: Snapshot[] = [
    {
      id: uuid(0x601),
      book_id: bookId,
      created_at: stamp(now, 2 * 1440),
      kind: 'final',
      name: '定稿',
      created_by_member_id: m.he,
      change_set_id: null,
      is_current_final: true,
      diff_to_now: 7,
    },
  ]
  return { changeSets, snapshots }
}

export function buildSampleTrip(today: string, now: Date = new Date()): SampleTrip {
  const bookId = SAMPLE.bookId
  const startDate = addDays(today, DAYS_UNTIL_START)
  const items = ITEM_SEEDS.map((s) => buildItem(s, startDate, bookId, now))
  addSampleCandidates(items, startDate, today)
  const bookings = buildBookings(bookId, startDate, now)
  for (const b of bookings) {
    const item = items.find((i) => i.id === b.item_id)
    if (item) item.booking_id = b.id
  }
  return {
    startDate,
    endDate: addDays(startDate, TRIP_DAYS - 1),
    members: buildMembers(bookId, now),
    days: [
      { date: addDays(startDate, 0), city: '雾川', title: '到雾川', drift: 0 },
      { date: addDays(startDate, 1), city: '雾川', title: '雾川一日', drift: 2 },
      { date: addDays(startDate, 2), city: '星原', title: '去星原', drift: 5 },
      { date: addDays(startDate, 3), city: '星原', title: '星原一日', drift: 0 },
      { date: addDays(startDate, 4), city: '星原', title: '回家', drift: 0 },
    ],
    items,
    legs: buildLegs(bookId, startDate, now),
    bookings,
    checks: {
      [startDate]: [{ kind: 'late_return', item_id: uuid(0x204), minutes: null }],
    },
    ...buildHistory(bookId, now),
  }
}
