/**
 * The 示例之旅's two items with candidates (openapi 0.10.0, milestone 7):
 * where to sleep the last night, still undecided with three invented places
 * and a deadline two days from "today", and 雾川拉面, already chosen out of
 * two. Every name is invented. Candidate ids 0xc0x; their 配图 0x70d–0x70e.
 */
import type { Candidate, Item } from '@/api/types'
import { addDays } from '@/lib/time'
import { uuid } from '../ids'

export const SAMPLE_CANDIDATES = {
  /** The undecided stay on day 4 (index 3). */
  stayItem: uuid(0x200 + 22),
  cabin: uuid(0xc01),
  starInn: uuid(0xc02),
  stayOn: uuid(0xc03),
  /** 雾川拉面 (item 21), chosen. */
  ramenItem: uuid(0x200 + 21),
  ramenStall: uuid(0xc04),
  stationNoodles: uuid(0xc05),
  /** Their 配图: our own picture of the cabin, the inn's from its website. */
  cabinPhoto: uuid(0x70d),
  starInnPhoto: uuid(0x70e),
} as const

const C = SAMPLE_CANDIDATES
const yen = (min: number, max: number) => ({ min, max, currency: 'JPY' })
const search = (q: string) => `https://www.google.com/maps/search/?api=1&query=${encodeURIComponent(q)}`

function candidate(c: Partial<Candidate> & Pick<Candidate, 'id' | 'name'>): Candidate {
  return {
    place: null,
    estimate: null,
    estimate_per_person: false,
    links: [],
    note: null,
    stay: null,
    transport: null,
    photo_ids: [],
    ...c,
  }
}

function lastNightStay(date: string): Candidate['stay'] {
  return {
    check_in_date: date,
    check_out_date: addDays(date, 1),
    check_in_time: '15:00',
    check_out_time: '10:00',
    room: null,
    guests: 3,
    confirmation_no: null,
  }
}

/** The three places for the last night, in the order the trip lists them. */
function stayOptions(date: string): Candidate[] {
  return [
    candidate({
      id: C.cabin,
      name: '湖畔小木屋',
      place: { name: '湖畔小木屋', address: '星原湖北岸 3 号', maps_url: search('湖畔小木屋') },
      estimate: yen(30000, 36000),
      links: [{ label: '预订页', url: 'https://example.org/lakeside-cabin' }],
      note: '能做饭，离湖边骑车的租车点很近。',
      stay: lastNightStay(date),
      photo_ids: [C.cabinPhoto],
    }),
    candidate({
      id: C.starInn,
      name: '星光旅店',
      place: { name: '星光旅店', address: '星原站前通 8 号', maps_url: search('星光旅店') },
      estimate: yen(8000, 9500),
      estimate_per_person: true,
      links: [{ label: '官网', url: 'https://example.org/starlight-inn' }],
      note: '离车站近，第二天赶车方便。',
      stay: lastNightStay(date),
      photo_ids: [C.starInnPhoto],
    }),
    candidate({
      id: C.stayOn,
      name: '继续住星原山庄',
      place: { name: '星原山庄', address: null, maps_url: search('星原山庄') },
      note: '不用搬行李，问问前台还有没有房。',
      stay: lastNightStay(date),
    }),
  ]
}

function ramenOptions(): Candidate[] {
  return [
    candidate({
      id: C.ramenStall,
      name: '雾川拉面',
      place: { name: '早市拉面摊', address: '雾川早市 2 排', maps_url: search('早市拉面摊') },
      estimate: yen(900, 1200),
      estimate_per_person: true,
    }),
    candidate({
      id: C.stationNoodles,
      name: '站前荞麦面',
      place: { name: '雾川站前面馆', address: '雾川站东口', maps_url: search('雾川站前面馆') },
      estimate: yen(1000, 1500),
      estimate_per_person: true,
    }),
  ]
}

/**
 * Adds the undecided stay (day 4) and turns 雾川拉面 into a chosen one.
 * `today` sets the deadline: two days from now, so 今天 and 和你有关 remind.
 */
export function addSampleCandidates(items: Item[], startDate: string, today: string): void {
  const ramen = items.find((i) => i.id === C.ramenItem)
  if (ramen) {
    const [chosen] = ramenOptions()
    Object.assign(ramen, {
      candidates: ramenOptions(),
      undecided: false,
      chosen_candidate_id: C.ramenStall,
      decide_by: null,
      place: chosen?.place ?? null,
      estimate: chosen?.estimate ?? null,
      estimate_per_person: true,
    })
  }
  const date = addDays(startDate, 3)
  const like = items.find((i) => i.date === date) ?? items[0]
  if (!like) return
  items.push({
    ...like,
    id: C.stayItem,
    date,
    sort: 'a160',
    time: { kind: 'period', label: '晚上' },
    title: '最后一晚住哪',
    type: 'stay',
    note: null,
    links: [],
    place: null,
    estimate: null,
    estimate_per_person: false,
    participant_ids: [],
    needs_booking: false,
    highlight: false,
    transport: null,
    stay: null,
    cover_photo_id: null,
    booking_id: null,
    attachment_ids: [],
    candidates: stayOptions(date),
    undecided: true,
    chosen_candidate_id: null,
    decide_by: addDays(today, 2),
  })
}
