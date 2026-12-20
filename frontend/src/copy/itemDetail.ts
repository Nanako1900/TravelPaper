/**
 * 行程里一项的详情 /b/:bookId/days/:date/items/:itemId (README "Item detail").
 *
 * Deliberately NOT part of `copy` (copy/index.ts): only the itinerary chunk,
 * which is always lazy, shows these words, and whatever `copy` holds lands in
 * the entry chunk. Import it directly: `import { itemDetail } from '@/copy/itemDetail'`.
 */
export const itemDetail = {
  back: '返回这一天',
  edit: '编辑',
  editNamed: (title: string) => `编辑 ${title}`,
  editTitle: '改这一条',
  backToDetail: '返回详情',
  label: (title: string) => `${title} 的详情`,
  gone: '这一条已经不在这一天了。',
  time: (primary: string, secondary: string | null) => (secondary ? `${primary}–${secondary}` : primary),
  photos: {
    open: (n: number, total: number) => (total > 1 ? `看大图（第 ${n} 张，共 ${total} 张）` : '看大图'),
    count: (n: number, total: number) => `${n} / ${total}`,
  },
  place: {
    heading: '地点',
    openMap: '在地图中打开',
    copyAddress: '复制地址',
    copy: '复制',
    copyNamed: (what: string) => `复制${what}`,
    copied: '已复制',
    copyFailed: '没能复制，长按地址自己复制。',
  },
  stay: {
    heading: '住宿',
    checkIn: '入住',
    checkOut: '退房',
    from: (time: string) => `${time} 起`,
    until: (time: string) => `${time} 前`,
    room: '房型',
    guests: (n: number) => `${n} 人`,
    confirmation: '确认号',
  },
  transport: {
    heading: '交通',
    route: (from: string, to: string) => `${from} → ${to}`,
    service: '班次',
    depart: '出发',
    arrive: '到达',
    seatClass: '座席',
    pax: '人数',
    paxValue: (n: number) => `${n} 人`,
    fare: '票价',
    farePerPerson: '每人',
    reservation: '预约号',
    seats: '座位',
    pickup: '取票',
  },
  booking: {
    heading: '预订',
    owner: '负责',
    unclaimed: '还没人认领',
    due: '截止',
    freeCancel: '免费取消到',
    paid: '已付',
    confirmation: '预订码',
    toList: '在预订清单里看',
  },
  vouchers: {
    heading: '凭证',
    show: '看凭证',
    showCount: (n: number) => `看凭证（${n}）`,
    hint: '订单截图、门票截图、PDF 都可以放这里，到了现场直接翻出来。',
  },
  more: {
    note: '备注',
    links: '链接',
    estimate: '预估花费',
    perPerson: '每人',
    next: '接下来',
    nextTo: (title: string) => `去 ${title}`,
  },
}
