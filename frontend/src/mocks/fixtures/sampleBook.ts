/**
 * Milestone 5 part of the 示例之旅: free pages, a few journal entries and the
 * read-only link. Invented and short; nothing here is a real trip or person.
 */
import type { ShareSettings } from '@/api/book.types'
import type { Journal, Page } from '@/api/types'
import { addDays } from '@/lib/time'
import { uuid } from '../ids'
import { SAMPLE } from './sampleTrip'

export const SAMPLE_BOOK = {
  pages: { notes: uuid(0xb51), packing: uuid(0xb52), rainPlan: uuid(0xb53), original: uuid(0xb54) },
  shareToken: 'sample-share-token',
} as const

/** The share settings as stored; the public URL is derived from the token on read. */
export type StoredShare = Omit<ShareSettings, 'url'>

function stamp(now: Date, minutesAgo: number): string {
  return new Date(now.getTime() - minutesAgo * 60_000).toISOString()
}

interface PageSeed {
  id: string
  title: string
  body: string
  sort: string
  kind?: Page['kind']
  pinnedDay?: number
  by: string
  minutesAgo: number
}

const NOTES = `# 留意事项

## 路上留意

- 雾川站东口出站最近
- 河边食堂**只收现金**
- 末班车 22:40，别玩太晚

| 事情 | 谁记着 |
| --- | --- |
| 退税单 | 阿树 |
| 电话卡 | 团团 |

详细的公交时刻看[雾川交通（示例）](https://example.com/wuchuan-bus)。

## 每天怎么走

| 天 | 城市 | 上午 | 午饭 | 下午 | 晚饭 | 怎么走 | 预算（每人） |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 第 1 天 | 雾川 | 坐车过来 | 车上吃便当 | 老街散步 | 河边食堂 | 步行为主 | ¥ 3,000 |
| 第 2 天 | 雾川 | 雾川博物馆，先看二楼的临时展 | 早市 | 竹林步道 | 汤屋里的定食 | 公交一日券 | ¥ 4,500 |
| 第 3 天 | 去星原 | 退房寄存 | 特急上 | 展望台看日落 | 山庄里吃 | 特急，对号座 | ¥ 6,000 |`

const PACKING = `1. 护照和复印件
2. 转换插头
3. 厚外套（看星星用）
4. 雨伞`

const RAIN = `如果第 4 天下雨：

- 上午不骑车，改去**星原工坊**多待一会儿
- 下午在湖畔面馆附近的书店躲雨`

const ORIGINAL = `（贴进来的原文，保留备查）
订单号 ORIGINAL-ONLY-0001，酒店确认单见邮件。`

export function buildSamplePages(startDate: string, now: Date): Page[] {
  const m = SAMPLE.members
  const seeds: PageSeed[] = [
    { id: SAMPLE_BOOK.pages.notes, title: '留意', body: NOTES, sort: 'h', by: m.he, minutesAgo: 600 },
    { id: SAMPLE_BOOK.pages.packing, title: '带什么', body: PACKING, sort: 'p', by: m.me, minutesAgo: 900 },
    {
      id: SAMPLE_BOOK.pages.rainPlan,
      title: '下雨怎么办',
      body: RAIN,
      sort: 't',
      pinnedDay: 3,
      by: m.he,
      minutesAgo: 300,
    },
    {
      id: SAMPLE_BOOK.pages.original,
      title: '原文',
      body: ORIGINAL,
      sort: 'w',
      kind: 'original',
      by: m.me,
      minutesAgo: 3000,
    },
  ]
  return seeds.map((s) => ({
    id: s.id,
    book_id: SAMPLE.bookId,
    version: 1,
    created_at: stamp(now, s.minutesAgo),
    updated_at: stamp(now, s.minutesAgo),
    updated_by_member_id: s.by,
    title: s.title,
    body_md: s.body,
    sort: s.sort,
    kind: s.kind ?? 'page',
    pinned_date: s.pinnedDay === undefined ? null : addDays(startDate, s.pinnedDay),
  }))
}

export function buildSampleJournals(startDate: string, now: Date): Journal[] {
  const m = SAMPLE.members
  const entry = (n: number, member: string, day: number, body: string): Journal => ({
    id: uuid(0xb70 + n),
    book_id: SAMPLE.bookId,
    version: 1,
    created_at: stamp(now, 200 - n),
    updated_at: stamp(now, 200 - n),
    updated_by_member_id: member,
    member_id: member,
    date: addDays(startDate, day),
    body_md: body,
  })
  return [
    entry(1, m.he, 0, '车晚了十分钟。河边的晚饭很好吃，老板送了一碟小菜。'),
    entry(2, m.me, 0, '老街比想的安静。**记得**明早早点出门。'),
  ]
}

export function buildSampleShare(now: Date): StoredShare {
  return {
    enabled: true,
    token: SAMPLE_BOOK.shareToken,
    expires_on: null,
    expires_at: null,
    mode: 'live',
    include: { stay_names: false, external_photos: false, journals: false, ledger: false, tax_refunds: false },
    version: 1,
    updated_at: stamp(now, 1440),
    updated_by_member_id: SAMPLE.members.he,
  }
}
