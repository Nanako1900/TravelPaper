/**
 * Every page state the spec covers, grouped by the eight sections of
 * docs/prompts/ios/02-build-all.md. Each state is reached through the mock
 * mode only: a route, localStorage switches (tp:mock-scenario,
 * tp:mock-trip-day, tp:mock-cover — frontend/README.md) and clicks in the page.
 * The mock data lives in the page: a full navigation starts the 示例之旅
 * again, so steps that change data move inside the app with `go()`.
 */
import { deflateSync } from 'node:zlib'

/** The clock: Tuesday 1 December 2026, 10:00 in the trip's time zone. Day 1 of the trip is 12/10. */
export const FROZEN_NOW = '2026-12-01T10:00:00+09:00'

export const SEGMENTS = [
  { id: 'foundation', title: '地基：登录、我的旅书、开一本、书内导航' },
  { id: 'reading', title: '今天与行程（只读）' },
  { id: 'ledger', title: '账本' },
  { id: 'album', title: '图册' },
  { id: 'editing', title: '手动编辑' },
  { id: 'activity-history-ai', title: '动态、历史、AI、设置' },
  { id: 'book', title: '旅书' },
]

const uuid = (n) => `0195f000-0000-7000-8000-${n.toString(16).padStart(12, '0')}`
const BOOK = uuid(0x1)
const B = `/b/${BOOK}`
const day = (n) => `2026-12-${String(10 + n).padStart(2, '0')}`
const item = (n) => uuid(0x200 + n)
const photo = (n) => uuid(0x800 + n)

const SCENARIO = 'tp:mock-scenario'
const TRIP_DAY = 'tp:mock-trip-day'
const COVER = 'tp:mock-cover'

// ---- helpers used by the actions ------------------------------------------------

/** Move inside the app without reloading (the mock data stays as it is). */
async function go(page, path) {
  await page.evaluate((p) => {
    window.history.pushState({}, '', p)
    window.dispatchEvent(new PopStateEvent('popstate'))
  }, path)
}
const button = (page, name, exact = true) => page.getByRole('button', { name, exact }).first()
const link = (page, name, exact = true) => page.getByRole('link', { name, exact }).first()
async function tap(page, name, { role = 'button', exact = true } = {}) {
  await page.getByRole(role, { name, exact }).first().click()
}
/** The 「… · 撤回」 toast stays a few seconds; wait it out so it does not cover the page. */
async function toastGone(page) {
  const toast = page.getByRole('status').filter({ hasText: '撤回' })
  await toast
    .first()
    .waitFor({ state: 'visible', timeout: 3000 })
    .catch(() => undefined)
  await toast
    .first()
    .waitFor({ state: 'detached', timeout: 20000 })
    .catch(() => undefined)
}
async function sheet(page) {
  await page.getByRole('dialog').first().waitFor({ state: 'visible', timeout: 5000 })
}

/** A small fictional PNG (a flat landscape colour), for the upload queue. */
export function samplePng(w = 64, h = 48, rgb = [120, 170, 210]) {
  const crcTable = Array.from({ length: 256 }, (_, n) => {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    return c >>> 0
  })
  const crc = (buf) => {
    let c = 0xffffffff
    for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8)
    return (c ^ 0xffffffff) >>> 0
  }
  const chunk = (type, data) => {
    const len = Buffer.alloc(4)
    len.writeUInt32BE(data.length)
    const td = Buffer.concat([Buffer.from(type), data])
    const c = Buffer.alloc(4)
    c.writeUInt32BE(crc(td))
    return Buffer.concat([len, td, c])
  }
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(w, 0)
  ihdr.writeUInt32BE(h, 4)
  ihdr[8] = 8
  ihdr[9] = 2
  const rows = []
  for (let y = 0; y < h; y++) {
    const row = [0]
    for (let x = 0; x < w; x++) {
      const ground = y > h * 0.6
      row.push(ground ? 70 : rgb[0], ground ? 110 : rgb[1], ground ? 80 : rgb[2])
    }
    rows.push(Buffer.from(row))
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(Buffer.concat(rows))),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

// ---- the states -------------------------------------------------------------------

const s = (segment, file, page, stateTitle, route, extra = {}) => ({ segment, file, page, stateTitle, route, ...extra })

const foundation = [
  s('foundation', 'login--default', '登录（我的旅书，未登录）', '默认', '/', {
    storage: { [SCENARIO]: 'logged-out' },
    how: '`tp:mock-scenario = logged-out`',
    notes: [
      '「开发登录」那张卡片只在开发模式出现，原生 App 不做（正式登录走系统的登录窗口，见设计文档 §3）。',
      '主要按钮「用 Nanako 登录」打开登录；原生里换成 `ASWebAuthenticationSession`。',
    ],
  }),
  s('foundation', 'home--default', '我的旅书', '默认', '/', {
    notes: [
      '点书的那一行进这本书的「今天」。「开一本」进开一本的表单（原生里是弹出的表单）。',
      '「连接 AI」进 /me/ai。',
    ],
  }),
  s('foundation', 'home--empty', '我的旅书', '空', '/', {
    storage: { [SCENARIO]: 'empty' },
    how: '`tp:mock-scenario = empty`',
  }),
  s('foundation', 'home--loading', '我的旅书', '加载骨架', '/', {
    storage: { [SCENARIO]: 'slow' },
    settle: 'skeleton',
    how: '`tp:mock-scenario = slow`，在数据回来之前截图',
  }),
  s('foundation', 'home--error', '我的旅书', '出错', '/', {
    waitFor: 'text=重试',
    storage: { [SCENARIO]: 'error' },
    how: '`tp:mock-scenario = error`',
  }),
  s('foundation', 'new-book--default', '开一本', '默认', '/new'),
  s('foundation', 'new-book--invalid', '开一本', '表单出错', '/new', {
    how: '什么都不填，点「开一本」',
    actions: async (page) => {
      await page.getByRole('button', { name: '开一本', exact: true }).last().click()
    },
    notes: ['出错的说明在输入框下方，输入框边线变成橙（应付）`--color-payable`。'],
  }),
  s('foundation', 'new-book--more', '开一本', '展开「更多」并加了一位同行人', '/new', {
    how: '点「更多」，点「加一位」',
    actions: async (page) => {
      await page.getByText('更多', { exact: true }).first().click()
      await tap(page, '加一位')
    },
  }),
  s('foundation', 'new-book--created', '开一本', '开好之后', '/new', {
    how: '填标题、日期，点「开一本」',
    actions: async (page) => {
      await createBook(page)
    },
  }),
  s('foundation', 'not-found--default', '找不到这一页', '默认', `/b/${uuid(0x999)}`),
]

const reading = [
  s('reading', 'today--before', '今天', '出发前', B, {
    notes: [
      '页头左上「我的旅书」返回根页面；右上是同行人头像、「设置」、「邀请」（胶囊按钮，打开邀请面板）。',
      '「和你有关」每一行可点，去对应的预订、日程或动态。「去整理」进待整理。「看改了什么」进历史的对比。',
      '预订清单里「我来订」「标为已订」直接在这里操作，完成后底部出现「已保存 · 撤回」。',
    ],
  }),
  s('reading', 'today--before-cover', '今天', '出发前，有封面', B, {
    storage: { [COVER]: 'busy' },
    fullPage: false,
    how: '`tp:mock-cover = busy`（画出来的示例封面）',
    notes: [
      '封面是页头的背景：宽度占满，高 `clamp(264px, 40svh, 340px)`（390×844 下 337.6），下面三层逐渐加重的模糊（3、8、18 px）再淡入底色，标题压在淡出的部分上。',
      '页头文字变白，压在暗色渐变上；右上操作变成磨砂胶囊。原生用系统材质（`.ultraThinMaterial`）近似即可。',
    ],
  }),
  s('reading', 'today--on-the-road', '今天', '路上（第 2 天 16:00）', B, {
    storage: { [TRIP_DAY]: '1 16:00' },
    how: '`tp:mock-trip-day = 1 16:00`',
    notes: ['底部导航上方悬浮「记一笔 · 拍一张」两个按钮，旅行期间在书内每一页都有。'],
  }),
  s('reading', 'today--back', '今天', '回来后', B, {
    storage: { [TRIP_DAY]: '5' },
    how: '`tp:mock-trip-day = 5`',
  }),
  s('reading', 'today--departures', '今天', '有人退出之后（departures 场景，路上）', B, {
    storage: { [SCENARIO]: 'departures', [TRIP_DAY]: '1 16:00' },
    how: '`tp:mock-scenario = departures`，`tp:mock-trip-day = 1 16:00`',
  }),
  s('reading', 'today--loading', '今天', '加载骨架', B, {
    storage: { [SCENARIO]: 'slow' },
    settle: 'skeleton',
    how: '`tp:mock-scenario = slow`',
  }),
  s('reading', 'today--error', '今天', '出错', B, {
    waitFor: 'text=重试',
    storage: { [SCENARIO]: 'error' },
    how: '`tp:mock-scenario = error`（书的概览返回 500）',
  }),
  s('reading', 'today--invite-sheet', '今天', '邀请面板', B, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '点右上「邀请」',
    actions: async (page) => {
      await tap(page, '邀请')
      await sheet(page)
    },
  }),
  s('reading', 'itinerary--day1', '行程', '第 1 天', `${B}/days/${day(0)}`, {
    notes: [
      '顶部日期条可横滑，选中的那天墨底白字；换一天时只有日期条下面的内容按日期方向横滑（原生用 `TabView` 的分页或自定义转场）。',
      '时间线每一条点进日程详情（推入）。「这一天还缺 3 处」是收起的一行，点开见 `itinerary--gaps-open`。',
      '「看这一天怎么走」进这一天怎么走；「这一天的照片 6 张」进图册只看这一天。',
    ],
  }),
  s('reading', 'itinerary--day4-candidates', '行程', '第 4 天（有待定项）', `${B}/days/${day(3)}`, {
    notes: ['待定的一条带琥珀标签「待定 · 3 个备选 · 12/3前决定」。'],
  }),
  s('reading', 'itinerary--gaps-open', '行程', '「这一天还缺什么」展开', `${B}/days/${day(0)}`, {
    how: '第 1 天，点「看看缺什么」',
    actions: async (page) => {
      await page.getByText('看看缺什么').first().click()
    },
    notes: ['展开后每一条可点到要补的地方；最后一行提示可以交给 AI，链接到连接 AI。'],
  }),
  s('reading', 'itinerary--empty', '行程', '空（新开的书）', '/new', {
    how: '开一本新书，点「打开空白的行程」',
    actions: async (page) => {
      await createBook(page)
      await page.getByRole('link', { name: '打开空白的行程' }).click()
    },
  }),
  s('reading', 'itinerary--loading', '行程', '加载骨架', `${B}/days/${day(0)}`, {
    storage: { [SCENARIO]: 'slow' },
    settle: 'skeleton',
    how: '`tp:mock-scenario = slow`',
  }),
  s('reading', 'item--stay', '日程详情', '住宿（入住河畔旅舍）', `${B}/days/${day(0)}/items/${item(2)}`, {
    notes: [
      '页面从右侧推入，左上「返回这一天」。右上「编辑」打开编辑面板（见 editing 段）。',
      '配图可左右滑、点开全屏；「在地图中打开」只用日程自己的地图链接；「复制地址」复制后出提示。',
      '没有内容的块整块不显示，不出现「未填写」。',
    ],
  }),
  s('reading', 'item--transport', '日程详情', '交通（雾川 → 星原 特急）', `${B}/days/${day(2)}/items/${item(10)}`),
  s('reading', 'item--activity', '日程详情', '活动（雾川博物馆）', `${B}/days/${day(1)}/items/${item(5)}`),
  s(
    'reading',
    'item--candidates-undecided',
    '日程详情',
    '待定：并排比较备选',
    `${B}/days/${day(3)}/items/${item(22)}`,
    {
      notes: ['备选在标题下横向并排，可横滑，每个带配图和来源、预估、地址、链接、备注和「定下这家」。'],
    },
  ),
  s('reading', 'item--candidates-chosen', '日程详情', '已定下（雾川拉面）', `${B}/days/${day(1)}/items/${item(21)}`, {
    notes: ['定下后读起来就是那个选项；其余收在「看另外 N 个备选」后面，旁边是「撤回决定」。'],
  }),
  s('reading', 'route--day1', '这一天怎么走', '第 1 天', `${B}/days/${day(0)}/route`),
  s('reading', 'route--day3', '这一天怎么走', '第 3 天（有长途票）', `${B}/days/${day(2)}/route`),
  s('reading', 'bookings--default', '预订清单', '默认', `${B}/bookings`, {
    notes: ['分三组：轮到你、别人在订、订好了和不用了。每张卡片里「我来订」「标为已订」「传凭证」「改」。'],
  }),
  s('reading', 'bookings--conflict', '预订清单', '版本冲突', `${B}/bookings`, {
    how: '在「星原手作工坊」上点「我来订」（示例数据里它总会和小禾冲突一次）',
    actions: async (page) => {
      const card = page.locator('li, article, section > div').filter({ hasText: '星原手作工坊' }).last()
      await card.getByRole('button', { name: '我来订' }).click()
      await page.waitForTimeout(800)
    },
  }),
]

const ledger = [
  s('ledger', 'ledger--default', '账本', '默认（余额、每个人、怎么结清、汇率、预算、明细）', `${B}/ledger`, {
    notes: [
      '整页依次是：我的余额（卡片）、每个人、怎么结清、汇率、预算和实际、明细。「记一笔」是这一页的主要按钮。',
      '应收蓝色带「+」，应付橙色带「−」，颜色之外始终有文字和正负号。',
      '明细每一行点开编辑面板；筛选是一排胶囊。',
    ],
  }),
  s('ledger', 'ledger--first-screen', '账本', '首屏', `${B}/ledger`, { fullPage: false }),
  s('ledger', 'ledger--add-expense', '账本', '记一笔面板', `${B}/ledger`, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '点「记一笔」',
    actions: async (page) => {
      await tap(page, '记一笔')
      await sheet(page)
    },
    notes: ['金额框自动聚焦，数字键盘；币种、谁付的、怎么分都有默认值。'],
  }),
  s('ledger', 'ledger--filter-tax', '账本', '明细只看退税', `${B}/ledger`, {
    how: '明细的筛选点「退税」',
    actions: async (page) => {
      await page.getByLabel('退税', { exact: true }).last().selectOption({ label: '标了退税的' })
    },
    focus: async (page) => page.getByRole('heading', { name: '明细' }).locator('xpath=ancestor::section[1]'),
  }),
  s('ledger', 'ledger--on-the-road', '账本', '路上（悬浮记一笔）', `${B}/ledger`, {
    storage: { [TRIP_DAY]: '1 16:00' },
    fullPage: false,
    how: '`tp:mock-trip-day = 1 16:00`',
  }),
  s('ledger', 'ledger--departures', '账本', '有人退出之后', `${B}/ledger`, {
    storage: { [SCENARIO]: 'departures' },
    how: '`tp:mock-scenario = departures`',
  }),
  s('ledger', 'ledger--loading', '账本', '加载骨架', `${B}/ledger`, {
    storage: { [SCENARIO]: 'slow' },
    settle: 'skeleton',
  }),
  s('ledger', 'ledger--empty', '账本', '空（新开的书）', '/new', {
    how: '开一本新书，进它的账本',
    actions: async (page) => {
      await go(page, `${await createBook(page)}/ledger`)
    },
  }),
  s('ledger', 'tax-refunds--default', '退税', '默认', `${B}/ledger/tax-refunds`),
  s('ledger', 'tax-refunds--before-flight', '退税', '回程那天的提醒', `${B}/ledger/tax-refunds`, {
    storage: { [TRIP_DAY]: '4 09:00' },
    how: '`tp:mock-trip-day = 4 09:00`（回程那天）',
  }),
]

const album = [
  s('album', 'album--by-day', '图册', '按天', `${B}/album`, {
    notes: [
      '照片墙三列，格子之间 1–2 像素的缝，贴边到屏幕两侧（不留页边距）。',
      '顶部一排筛选胶囊可横滑；「按天 / 按景点」是分段切换。点照片打开大图。',
      'HEIC/DNG 没有预览的格子显示格式和文件名（见 `album--no-preview`）。',
    ],
  }),
  s('album', 'album--by-place', '图册', '按景点', `${B}/album?by=place`),
  s('album', 'album--one-day', '图册', '只看第 1 天', `${B}/album?date=${day(0)}`),
  s('album', 'album--viewer', '图册', '大图', `${B}/album?photo=${photo(1)}`, {
    fullPage: false,
    scope: '[role="dialog"]',
    notes: ['全屏黑底，左右滑换一张；下方是谁拍的、什么时候、归在哪，和「下载原图」「存到手机」「改归属」「删除」。'],
  }),
  s('album', 'album--viewer-no-preview', '图册', '大图：没有预览的格式', `${B}/album?photo=${photo(11)}`, {
    fullPage: false,
    scope: '[role="dialog"]',
  }),
  s('album', 'album--move-sheet', '图册', '改归属面板', `${B}/album?photo=${photo(1)}`, {
    fullPage: false,
    scope: '[role="dialog"]:last-of-type',
    how: '大图里点「改归属」',
    actions: async (page) => {
      await page.getByRole('button', { name: '改归属' }).last().click()
      await page.waitForTimeout(400)
    },
  }),
  s('album', 'album--select', '图册', '多选', `${B}/album`, {
    how: '点「选择」，再点两张照片',
    actions: async (page) => {
      await tap(page, '选择')
      const tiles = page.getByRole('button', { name: /^选中 / })
      await tiles.nth(0).click()
      await tiles.nth(1).click()
    },
    notes: ['选择模式下格子右上角出现勾选圈，底部出现操作条（下载、改归属、删除）。'],
  }),
  s('album', 'album--upload-queue', '图册', '上传队列', `${B}/album`, {
    how: '「从相册选」选两张画出来的示例图',
    actions: async (page) => {
      const input = page.locator('input[type="file"]').first()
      await input.setInputFiles([
        { name: '示例-湖.png', mimeType: 'image/png', buffer: samplePng(64, 48, [120, 170, 210]) },
        { name: '示例-山.png', mimeType: 'image/png', buffer: samplePng(64, 48, [210, 170, 120]) },
      ])
      await page.waitForTimeout(1500)
    },
  }),
  s('album', 'album--empty', '图册', '空（新开的书）', '/new', {
    how: '开一本新书，进它的图册',
    actions: async (page) => {
      await go(page, `${await createBook(page)}/album`)
    },
  }),
  s('album', 'album--loading', '图册', '加载骨架', `${B}/album`, {
    storage: { [SCENARIO]: 'slow' },
    settle: 'skeleton',
  }),
]

/** Opens a new empty book through the 开一本 form; ends on its 开好了 page. Returns the book's path. */
async function createBook(page) {
  await page.getByLabel('标题').fill('周末小旅')
  await page.getByLabel('出发').fill('2026-12-19')
  await page.getByLabel('回来').fill('2026-12-20')
  await page.getByRole('button', { name: '开一本', exact: true }).last().click()
  const enter = page.getByRole('link', { name: '进入这本书' })
  await enter.waitFor({ state: 'visible' })
  const href = await enter.getAttribute('href')
  return /\/b\/[^/?#]+/.exec(href ?? '')?.[0] ?? ''
}

const editing = [
  s('editing', 'item-editor--stay', '编辑日程', '编辑面板（住宿）', `${B}/days/${day(0)}/items/${item(2)}?edit=1`, {
    fullPage: false,
    scope: '[role="dialog"]',
    notes: ['原生用 `.sheet`，带高度档位，可下拉关闭；保存后收起并出现撤回提示。'],
  }),
  s('editing', 'item-editor--new', '编辑日程', '加一项', `${B}/days/${day(0)}`, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '行程页点「加一项」',
    actions: async (page) => {
      await page.getByRole('button', { name: '加一项' }).first().click()
      await sheet(page)
    },
  }),
  s('editing', 'day-editor--default', '改这一天', '面板', `${B}/days/${day(0)}`, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '行程页点「改这一天」',
    actions: async (page) => {
      await page.getByRole('button', { name: '改这一天' }).first().click()
      await sheet(page)
    },
  }),
  s('editing', 'leg-editor--default', '改这一段', '面板', `${B}/days/${day(0)}/route`, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '这一天怎么走，点第一个「改这一段」',
    actions: async (page) => {
      await page.getByRole('button', { name: '改这一段' }).first().click()
      await sheet(page)
    },
  }),
  s('editing', 'itinerary--saved-toast', '行程', '保存之后的撤回提示', `${B}/days/${day(0)}/items/${item(2)}?edit=1`, {
    fullPage: false,
    how: '编辑面板里把「做什么」改成「入住河畔旅舍（改）」，点「保存」',
    actions: async (page) => {
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('做什么', { exact: true }).first().fill('入住河畔旅舍（改）')
      await dialog.getByRole('button', { name: '保存' }).first().click()
      await page.getByRole('status').filter({ hasText: '撤回' }).first().waitFor({ state: 'visible' })
    },
  }),
  s('editing', 'booking-editor--default', '预订', '编辑面板', `${B}/bookings`, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '预订清单，第一张卡片点「改」',
    actions: async (page) => {
      await page.getByRole('button', { name: /^改「/ }).first().click()
      await sheet(page)
    },
  }),
  s('editing', 'inbox--default', '待整理', '默认', `${B}/inbox`, {
    notes: ['「拍一张」是主要按钮（打开相机），「选文件」次要。每张图点开后有整理的结果等确认，也可以自己填。'],
  }),
  s('editing', 'inbox--open', '待整理', '点开一张', `${B}/inbox`, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '点第一张图',
    actions: async (page) => {
      await page.locator('ul li button').first().click()
      await sheet(page)
    },
  }),
  s('editing', 'cover-sheet--default', '今天', '加封面面板', B, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '今天页点「加封面」',
    actions: async (page) => {
      await page.getByRole('button', { name: '加封面' }).first().click()
      await sheet(page)
    },
  }),
]

const activityHistoryAi = [
  s('activity-history-ai', 'activity--default', '动态', '默认（含等确认的 AI 改动）', `${B}/activity`, {
    notes: [
      '「等确认」组是琥珀色的卡片：只有让 AI 改的那个人本人能点「生效」或「丢弃」。',
      '每一组可「展开每一处」，「整组撤回」撤回整组；回收站在最下面。',
    ],
  }),
  s('activity-history-ai', 'activity--group-open', '动态', '展开一组', `${B}/activity`, {
    how: '点第一个「展开每一处」',
    actions: async (page) => {
      await page.getByRole('button', { name: '展开每一处' }).first().click()
    },
  }),
  s('activity-history-ai', 'history--default', '历史', '默认（和定稿相比）', `${B}/history`, {
    notes: ['对比的每一行：类型标签（新增绿、删除橙、修改蓝）、标题、旧值 → 新值、谁改的、「恢复」。'],
  }),
  s('activity-history-ai', 'history--compare-version', '历史', '选一版和现在比', `${B}/history`, {
    how: '在「订完酒店」那一版点「和现在比」',
    actions: async (page) => {
      await page.getByRole('button', { name: '和现在比' }).nth(4).click()
      await page.waitForTimeout(500)
    },
    focus: async (page) => page.getByRole('heading', { name: '对比' }).locator('xpath=ancestor::section[1]'),
  }),
  s('activity-history-ai', 'history--save-sheet', '历史', '存一版', `${B}/history`, {
    fullPage: false,
    scope: '[role="dialog"]',
    actions: async (page) => {
      await tap(page, '存一版')
      await sheet(page)
    },
  }),
  s('activity-history-ai', 'connect-ai--default', '连接 AI', '默认', '/me/ai', {
    notes: ['每个连接一张卡片，「改动先等我确认」是开关；「改范围」打开范围面板，「断开」要确认。'],
  }),
  s('activity-history-ai', 'connect-ai--scope-sheet', '连接 AI', '改范围面板', '/me/ai', {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '「Claude」那个连接点「改范围」',
    actions: async (page) => {
      await page.getByRole('button', { name: '改范围' }).last().click()
      await sheet(page)
    },
  }),
  s('activity-history-ai', 'settings--default', '这本书的设置', '默认', `${B}/settings`),
  s('activity-history-ai', 'settings--archived-today', '今天', '书已归档', `${B}/settings`, {
    how: '设置里点「归档这本书」，回到今天',
    actions: async (page) => {
      await page.getByRole('button', { name: '归档这本书' }).first().click()
      const confirm = page.getByRole('dialog').getByRole('button', { name: /归档/ })
      if (await confirm.count()) await confirm.first().click()
      await toastGone(page)
      await go(page, B)
    },
    notes: ['归档后顶部一条说明，所有写的入口隐藏或禁用。'],
  }),
  s('activity-history-ai', 'settings--archived-day', '行程', '书已归档', `${B}/settings`, {
    how: '设置里点「归档这本书」，再去第 1 天',
    actions: async (page) => {
      await page.getByRole('button', { name: '归档这本书' }).first().click()
      const confirm = page.getByRole('dialog').getByRole('button', { name: /归档/ })
      if (await confirm.count()) await confirm.first().click()
      await toastGone(page)
      await go(page, `${B}/days/${day(0)}`)
    },
  }),
  s('activity-history-ai', 'join--logged-out', '邀请', '没登录', '/join/sample-invite-token', {
    storage: { [SCENARIO]: 'logged-out' },
    how: '`tp:mock-scenario = logged-out`',
    notes: ['封面：去哪、哪几天、谁邀请的；一个主要按钮「用 Nanako 登录并加入」。开发登录卡片原生不做。'],
  }),
  s('activity-history-ai', 'join--member', '邀请', '已经在书里', '/join/sample-invite-token'),
  s('activity-history-ai', 'claim--default', '认领名字', '默认', '/', {
    how: '退出登录，在邀请页用开发登录以另一个名字登录（「新朋友」），进认领页',
    actions: async (page) => {
      await tap(page, '退出登录')
      await page.waitForTimeout(500)
      await go(page, '/join/sample-invite-token')
      await page.waitForTimeout(800)
      await page.getByRole('textbox').first().fill('新朋友')
      await page.getByRole('textbox').first().press('Enter')
      await page.waitForTimeout(800)
      await go(page, '/join/sample-invite-token/claim')
    },
  }),
]

const bookSeg = [
  s('book', 'reader--default', '旅书', '阅读页', `${B}/book`, {
    maxNodes: 60,
    notes: [
      '阅读排版：标题用宋体（`--font-serif`），正文黑体。整页很长，表只量到前 60 个元素，其余结构重复（每一天一章）。',
      '目录每一行跳到对应的章；「分享」「导出」「打印」「管理页面」在封面下。',
    ],
  }),
  s('book', 'reader--first-screen', '旅书', '首屏', `${B}/book`, { fullPage: false }),
  s('book', 'reader--export-sheet', '旅书', '导出面板', `${B}/book`, {
    fullPage: false,
    scope: '[role="dialog"]',
    how: '点「导出」',
    actions: async (page) => {
      await tap(page, '导出')
      await sheet(page)
    },
  }),
  s('book', 'reader--error', '旅书', '出错', `${B}/book`, {
    waitFor: 'text=重试',
    storage: { [SCENARIO]: 'error' },
  }),
  s('book', 'book-pages--default', '自由页面', '默认', `${B}/book/pages`),
  s('book', 'journal--default', '手记', '默认', `${B}/book/journal/${day(0)}`),
  s('book', 'share-settings--default', '只读链接', '默认', `${B}/book/share`),
]

/** Page states the spec does not show, and why. Kept in the index (README). */
export const NOT_COVERED = [
  { what: '只读分享页 `/s/:token`', why: '原生不做（设计文档 §4：用系统浏览器打开网页）' },
  { what: '`/b/:bookId/items/:itemId`', why: '只是跳转，没有自己的界面：读出日程在哪一天后换成日程详情' },
  {
    what: '离线：底部「离线 · N 笔待同步」、明细里的「待同步」、「这一页还没存到手机里」',
    why: '开发模式的假数据由 Service Worker 应答，断网也照样返回；要看这些状态得用 `build:mock` + `preview:mock` 并断网，本脚本没做。行为见 frontend/README「Offline」',
  },
  {
    what: '日程、路段、手记的版本冲突',
    why: '假数据只在「星原手作工坊」的认领上制造一次冲突（已截：`reading/bookings--conflict`）；冲突的样子各处共用 `ConflictNotice`，见组件 `conflict-notice`',
  },
  {
    what: '待整理、动态、自由页面为空',
    why: '假数据没有对应的场景（`empty` 场景只清空书的列表）。空状态的样子见组件 `empty-state`；动态的回收站为空已在 `activity--default` 里',
  },
  {
    what: '图册上传队列「正在上传 N%」的进度',
    why: '假数据瞬间传完，截到的是「已传好」；进度行与它同一种样式，文案见 `src/copy/album.ts` 的 `queue.status`',
  },
  {
    what: '上传失败的各种原因（图册满了、太大、不是照片、限流）',
    why: '假数据不会返回这些错误。文案在 `src/copy/album.ts` 的 `queue.error`、`queue.wait`，样式与队列里的一行相同',
  },
  { what: '我的旅书里「发不出去的账」', why: '要先有离线时记下、之后又不能再打开的书里的账，开发模式造不出来' },
  {
    what: '大图里的「存到手机」进度和分享面板、凭证 PDF',
    why: '依赖下载和系统分享面板；原生用系统组件（设计文档 §7）',
  },
  { what: '日程详情里配图的全屏查看', why: '与图册的大图同一种样式，见 `album--viewer`' },
  {
    what: '设置里的二次确认（改名、移出、删除这本书、退出这本书）',
    why: '只截了设置页本身和归档后的结果；确认都是同一种底部面板，见组件 `bottom-sheet`',
  },
  { what: '电脑上的两栏布局', why: '原生只做 iPhone 竖屏' },
  { what: '「有新版本 · 刷新」、下拉刷新、页面转场', why: '网页特有，原生用系统行为（见「给原生实现的提示」）' },
]

export const states = [...foundation, ...reading, ...ledger, ...album, ...editing, ...activityHistoryAi, ...bookSeg]

export const helpers = { go, button, link, tap, sheet, B, day, item, photo }
