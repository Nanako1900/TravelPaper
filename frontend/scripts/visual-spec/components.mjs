/**
 * Component sheets (docs/design/reference/components/): every component of
 * ui.md §6, each variant measured where it really appears in the mock app.
 * One page is opened per source state; each variant is a locator in it.
 */
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { openState, settle } from './browser.mjs'
import { collectInPage } from './collect.mjs'
import { squeezePng } from './pngsqueeze.mjs'
import { kindOf } from './markdown.mjs'
import { states } from './states.mjs'
import { TokenNamer } from './tokens.mjs'

const byFile = (f) => {
  const st = states.find((s) => s.file === f)
  if (!st) throw new Error(`no state ${f}`)
  return st
}

const text = (page, t, sel = '*') =>
  page
    .locator(sel)
    .filter({ hasText: new RegExp(`^${t}$`) })
    .first()

/**
 * component: file name (and heading), variants: [{ name, from: state file, pick(page) → Locator, before?(page) }]
 */
export const componentSpecs = [
  {
    id: 'bottom-nav',
    title: '底部导航',
    ui: '五个标签，当前的那个是蓝色粗体',
    variants: [
      { name: '整条', from: 'today--before', pick: (p) => p.getByRole('navigation').last() },
      {
        name: '选中的标签',
        from: 'today--before',
        pick: (p) => p.getByRole('navigation').last().locator('a[aria-current="page"]'),
      },
      {
        name: '未选中的标签',
        from: 'today--before',
        pick: (p) => p.getByRole('navigation').last().locator('a:not([aria-current])').first(),
      },
    ],
  },
  {
    id: 'page-header',
    title: '页头',
    ui: '标题，左上方可以有"返回"，右上方最多一个操作',
    variants: [
      { name: '带返回和操作（预订清单）', from: 'bookings--default', pick: (p) => p.locator('header').first() },
      { name: '带小字和操作（图册）', from: 'album--by-day', pick: (p) => p.locator('header').first() },
      { name: '今天的页头（书名、头像、设置、邀请）', from: 'today--before', pick: (p) => p.locator('header').first() },
      {
        name: '小节标题带旁注',
        from: 'today--before',
        pick: (p) => p.getByRole('heading', { name: '预订清单' }).locator('..'),
      },
    ],
  },
  {
    id: 'card',
    title: '卡片',
    ui: '内容的容器：白底、1 像素边线、圆角 14、无投影',
    variants: [
      {
        name: '默认（内边距 16）',
        from: 'today--before',
        pick: (p) => p.locator('[class*="rounded-card"]').filter({ hasText: '待整理' }).first(),
      },
      {
        name: '列表卡片（行自带内边距）',
        from: 'today--before',
        pick: (p) => p.locator('[class*="rounded-card"]').filter({ hasText: '星原山庄 2 晚' }).first(),
      },
      {
        name: '列表卡片的一行',
        from: 'today--before',
        pick: (p) =>
          p
            .locator('[class*="rounded-card"]')
            .filter({ hasText: '星原山庄 2 晚' })
            .first()
            .locator(':scope > *')
            .first(),
      },
      {
        name: '要处理的提醒卡片',
        from: 'today--before',
        pick: (p) => p.locator('[class*="rounded-card"]').filter({ hasText: '还没定下' }).first(),
      },
    ],
  },
  {
    id: 'status-tag',
    title: '状态标签',
    ui: '小的圆角标签，按 §3 的颜色规则',
    variants: [
      { name: '要处理 attention（待订）', from: 'bookings--default', pick: (p) => text(p, '待订', 'span').first() },
      { name: '办完了 done（已订）', from: 'bookings--default', pick: (p) => text(p, '已订', 'span').first() },
      {
        name: '修改 accent',
        from: 'history--default',
        pick: (p) => p.locator('span[class*="rounded-tag"]').filter({ hasText: '修改' }).first(),
      },
      {
        name: '新增 done',
        from: 'history--default',
        pick: (p) => p.locator('span[class*="rounded-tag"]').filter({ hasText: '新增' }).first(),
      },
      {
        name: '删除 removed',
        from: 'activity--default',
        pick: (p) => p.locator('span[class*="rounded-tag"]').filter({ hasText: '删除' }).first(),
      },
      {
        name: '中性 neutral（定稿于）',
        from: 'today--before',
        pick: (p) => p.locator('span[class*="rounded-tag"]').filter({ hasText: '定稿于' }).first(),
      },
      {
        name: '待定（时间线里）',
        from: 'itinerary--day4-candidates',
        pick: (p) => p.locator('span[class*="rounded-tag"]').filter({ hasText: '待定' }).first(),
      },
    ],
  },
  {
    id: 'button',
    title: '按钮',
    ui: '一屏里只有一个主要按钮（墨底白字或蓝底白字），其余是描边的次要按钮',
    variants: [
      { name: '主要 primary（墨底）', from: 'today--before', pick: (p) => p.getByRole('link', { name: '去整理' }) },
      {
        name: '主要 primary（按钮，开一本）',
        from: 'new-book--default',
        pick: (p) => p.getByRole('button', { name: '开一本', exact: true }).last(),
      },
      {
        name: '次要 secondary',
        from: 'today--before',
        pick: (p) => p.getByRole('button', { name: '标为已订' }).first(),
      },
      {
        name: '强调描边 accent-outline',
        from: 'today--before',
        pick: (p) => p.getByRole('button', { name: '我来订' }).first(),
      },
      {
        name: '胶囊 pill（页头操作）',
        from: 'today--before',
        pick: (p) => p.getByRole('button', { name: '邀请' }).first(),
      },
      {
        name: '文字链接按钮 link',
        from: 'today--before',
        pick: (p) => p.getByRole('button', { name: '加封面' }).first(),
      },
      {
        name: '禁用 disabled（认领页，没选时）',
        from: 'claim--default',
        pick: (p) => p.locator('button:disabled').first(),
      },
    ],
  },
  {
    id: 'date-strip',
    title: '日期条',
    ui: '一排日期，当前的那天是墨底白字',
    variants: [
      { name: '整条', from: 'itinerary--day1', pick: (p) => p.locator('[role="group"]').first() },
      {
        name: '选中',
        from: 'itinerary--day1',
        pick: (p) => p.locator('[role="group"] [aria-pressed="true"], [role="group"] [aria-current]').first(),
      },
      {
        name: '未选中',
        from: 'itinerary--day1',
        pick: (p) => p.locator('[role="group"] [aria-pressed="false"], [role="group"] a:not([aria-current])').first(),
      },
    ],
  },
  {
    id: 'timeline-row',
    title: '时间线的一条',
    ui: '左边时刻，右边标题、备注、状态标签；可以带小图',
    variants: [
      {
        name: '带备注',
        from: 'itinerary--day1',
        pick: (p) => p.getByRole('button').filter({ hasText: '到雾川站' }).first(),
      },
      {
        name: '带状态标签（已订）',
        from: 'itinerary--day1',
        pick: (p) => p.getByRole('button').filter({ hasText: '入住河畔旅舍' }).first(),
      },
      {
        name: '时段（上午）',
        from: 'itinerary--day4-candidates',
        pick: (p) => p.getByRole('button').filter({ hasText: '湖边骑车' }).first(),
      },
      {
        name: '待定项',
        from: 'itinerary--day4-candidates',
        pick: (p) => p.getByRole('button').filter({ hasText: '最后一晚住哪' }).first(),
      },
      {
        name: '紧凑（今天页）',
        from: 'today--before',
        pick: (p) => p.getByRole('button').filter({ hasText: '到雾川站' }).first(),
      },
    ],
  },
  {
    id: 'leg-connector',
    title: '路段',
    ui: '两条日程项之间的虚线连接，写方式和时长，右边"看这一段"',
    variants: [
      {
        name: '只有方式和时长（这一天怎么走，第一段）',
        from: 'route--day1',
        pick: (p) => p.locator('div[class*="pl-[25px]"]').first(),
      },
      { name: '带备注和「看这一段」', from: 'route--day1', pick: (p) => p.locator('div[class*="pl-[25px]"]').nth(1) },
    ],
  },
  {
    id: 'money',
    title: '金额',
    ui: '带币种符号，千分位，等宽数字；日元人民币同时出现时写 JP¥ / CN¥',
    variants: [
      {
        name: '余额里的大号金额',
        from: 'ledger--default',
        pick: (p) =>
          p
            .locator('p, span')
            .filter({ hasText: /^应付 -CN¥/ })
            .first(),
      },
      { name: '应收（每个人）', from: 'ledger--default', pick: (p) => text(p, '\\+CN¥1,942\\.58', 'span').first() },
      { name: '应付（每个人）', from: 'ledger--default', pick: (p) => text(p, '-CN¥1,142\\.02', 'span').last() },
      {
        name: '明细里的原币和折算',
        from: 'ledger--default',
        pick: (p) => text(p, 'JP¥16,500', 'span').first().locator('..'),
      },
    ],
  },
  {
    id: 'member-avatar',
    title: '同行人头像',
    ui: '圆形，名字的第一个字，底色按 Member.color',
    variants: [
      {
        name: '叠放的一组（今天页头）',
        from: 'today--before',
        pick: (p) => p.locator('header [role="img"]').first().locator('..'),
      },
      { name: '单个（已登录）', from: 'today--before', pick: (p) => p.locator('header [role="img"]').first() },
      { name: '单个（未认领，半透明）', from: 'today--before', pick: (p) => p.locator('header [role="img"]').nth(2) },
      { name: '列表里（账本·每个人）', from: 'ledger--default', pick: (p) => p.locator('main [role="img"]').first() },
    ],
  },
  {
    id: 'switch',
    title: '开关',
    ui: '带文字标签，可以用键盘操作',
    variants: [
      {
        name: '关',
        from: 'connect-ai--default',
        pick: (p) => p.locator('[role="switch"][aria-checked="false"]').last().locator('xpath=..'),
      },
      {
        name: '开（点一下之后）',
        from: 'connect-ai--default',
        before: async (p) => p.locator('[role="switch"]').last().click(),
        pick: (p) => p.locator('[role="switch"]').last().locator('xpath=../..'),
      },
      {
        name: '禁用（只读连接）',
        from: 'connect-ai--default',
        pick: (p) => p.locator('[role="switch"]:disabled').first().locator('xpath=..'),
      },
    ],
  },
  {
    id: 'input',
    title: '输入框',
    ui: '44 高，强边线，圆角 10；出错时边线变橙；表单的每个输入框都有标签',
    variants: [
      { name: '默认（带标签）', from: 'new-book--default', pick: (p) => p.getByLabel('标题').locator('xpath=..') },
      {
        name: '聚焦',
        from: 'new-book--default',
        before: async (p) => p.getByLabel('标题').focus(),
        pick: (p) => p.getByLabel('标题'),
      },
      { name: '出错（带说明）', from: 'new-book--invalid', pick: (p) => p.getByLabel('标题').locator('xpath=..') },
      { name: '日期', from: 'new-book--default', pick: (p) => p.getByLabel('出发') },
      { name: '选择框', from: 'new-book--more', pick: (p) => p.locator('select').first() },
    ],
  },
  {
    id: 'choice',
    title: '选项（Choice）',
    ui: '44 高的单选或多选胶囊',
    variants: [
      {
        name: '记一笔面板里的一组',
        from: 'ledger--add-expense',
        pick: (p) => p.getByRole('dialog').locator('fieldset').first(),
      },
      {
        name: '选中',
        from: 'ledger--add-expense',
        pick: (p) => p.getByRole('dialog').locator('label:has(input:checked)').first(),
      },
      {
        name: '未选中',
        from: 'ledger--add-expense',
        pick: (p) => p.getByRole('dialog').locator('label:has(input:not(:checked))').first(),
      },
    ],
  },
  {
    id: 'bottom-sheet',
    title: '底部面板',
    ui: '从底部弹出的编辑面板，保存后收起',
    variants: [
      { name: '记一笔', from: 'ledger--add-expense', pick: (p) => p.getByRole('dialog').first() },
      { name: '编辑日程', from: 'item-editor--stay', pick: (p) => p.getByRole('dialog').first() },
    ],
  },
  {
    id: 'figure',
    title: '配图',
    ui: '自己拍的不写来源；网上的图写「来源：名字」；AI 图标明「AI 生成」；没有图时不留空位',
    variants: [
      {
        name: '日程详情的配图（可横滑，带来源）',
        from: 'item--stay',
        pick: (p) => p.locator('li[class*="snap-center"]').first().locator('xpath=../..'),
      },
      { name: '行程页这一天的配图', from: 'itinerary--day1', pick: (p) => p.locator('figure').first() },
    ],
  },
  {
    id: 'empty-state',
    title: '空状态',
    ui: '一句话，加两个入口："让 AI 填"和"加一项"；只是记录的页面只有一句话',
    variants: [
      {
        name: '带两个入口（新书的一天）',
        from: 'itinerary--empty',
        pick: (p) => p.locator('[class*="border-dashed"][class*="rounded-card"]').first(),
      },
      { name: '只有一句话（回收站）', from: 'activity--default', pick: (p) => text(p, '回收站是空的。', 'p').first() },
    ],
  },
  {
    id: 'diff-row',
    title: '对比的一行',
    ui: '类型标签（新增、删除、修改）、标题、旧值和新值、谁改的、"恢复"',
    variants: [
      {
        name: '修改',
        from: 'history--default',
        pick: (p) => p.locator('li').filter({ hasText: '竹林步道' }).filter({ hasText: '恢复' }).first(),
      },
      {
        name: '新增',
        from: 'history--default',
        pick: (p) => p.locator('li').filter({ hasText: '新增' }).filter({ hasText: '恢复' }).first(),
      },
      {
        name: '删除（动态里）',
        from: 'activity--default',
        pick: (p) => p.locator('li').filter({ hasText: '删除' }).first(),
      },
    ],
  },
  {
    id: 'undo-toast',
    title: '撤回提示',
    ui: '保存或删除之后，底部出现几秒的"已保存 · 撤回"',
    variants: [
      {
        name: '已保存 · 撤回',
        from: 'itinerary--saved-toast',
        pick: (p) => p.getByRole('status').filter({ hasText: '撤回' }).first(),
      },
    ],
  },
  {
    id: 'banner',
    title: '归档横幅',
    ui: '书已归档：页面只读，顶部有一条说明',
    variants: [{ name: '归档', from: 'settings--archived-today', pick: (p) => p.locator('[role="note"]').first() }],
  },
  {
    id: 'conflict-notice',
    title: '版本冲突',
    ui: '告诉用户谁刚改过这条，显示对方的版本，由用户决定用哪个',
    variants: [{ name: '预订清单里', from: 'bookings--conflict', pick: (p) => p.locator('[role="alert"]').first() }],
  },
  {
    id: 'error-state',
    title: '出错',
    ui: '一句中文的说明加"重试"',
    variants: [{ name: '我的旅书', from: 'home--error', pick: (p) => p.locator('[role="alert"]').first() }],
  },
  {
    id: 'skeleton',
    title: '加载骨架',
    ui: '用骨架占位，不用整页的转圈',
    variants: [{ name: '今天', from: 'today--loading', pick: (p) => p.locator('[aria-busy="true"]').first() }],
  },
  {
    id: 'segmented',
    title: '分段切换与筛选胶囊',
    ui: '（ui.md 未单列）图册的按天/按景点、筛选的一排胶囊',
    variants: [
      { name: '分段切换', from: 'album--by-day', pick: (p) => p.getByRole('button', { name: '按天' }).locator('..') },
      { name: '筛选胶囊（选中）', from: 'album--by-day', pick: (p) => p.getByRole('link', { name: '全部' }).first() },
      {
        name: '筛选胶囊（未选中）',
        from: 'album--by-day',
        pick: (p) => p.getByRole('link', { name: /第1天/ }).first(),
      },
    ],
  },
  {
    id: 'on-the-road',
    title: '记一笔 · 拍一张（路上悬浮）',
    ui: '旅行期间悬浮在各页之上的主要按钮',
    variants: [
      {
        name: '账本页上',
        from: 'ledger--on-the-road',
        pick: (p) => p.getByRole('button', { name: '记一笔' }).last().locator('xpath=../..'),
      },
    ],
  },
]

const r1 = (n) => (Math.round(n * 10) / 10).toString()

/** What a variant table's 备注 column says: opacity, focus ring, shadow. */
function extras(n, namer, where) {
  const bits = []
  if (n.opacity !== null) bits.push(`不透明度 ${n.opacity}`)
  if (n.outline)
    bits.push(`焦点环 ${n.outline.w} ${namer.color(n.outline.color, 'border', where)}，外扩 ${n.outline.offset}`)
  if (n.shadow) bits.push(`阴影 ${n.shadow}`)
  if (n.repeat) bits.push(`重复 ×${n.repeat.count}，间距 ${n.repeat.step}`)
  return bits.join('；')
}

async function measureVariant(page, locator, outPng) {
  await locator.waitFor({ state: 'visible', timeout: 4000 })
  await locator.scrollIntoViewIfNeeded()
  await locator.evaluate((el) => el.setAttribute('data-spec-target', '1'))
  const data = await page.evaluate(collectInPage, { scope: '[data-spec-target]', maxNodes: 14, includeRoot: true })
  const box = await locator.boundingBox()
  const vp = page.viewportSize()
  const m = 8
  const clip = {
    x: Math.max(0, box.x - m),
    y: Math.max(0, box.y - m),
    width: Math.min(vp.width, box.x + box.width + m) - Math.max(0, box.x - m),
    height: Math.min(vp.height, box.y + box.height + m) - Math.max(0, box.y - m),
  }
  await page.screenshot({ path: outPng, clip, animations: 'disabled', caret: 'hide' })
  squeezePng(outPng)
  await locator.evaluate((el) => el.removeAttribute('data-spec-target'))
  return data
}

function variantTable(data, namer, prefix) {
  const rows = [
    '| # | 元素 | 宽×高 | 相对根的位置 | 内边距 | 字 | 字色 | 背景 | 边线 | 圆角 |',
    '|---|---|---|---|---|---|---|---|---|---|',
  ]
  const root = data.nodes[0]
  for (const n of data.nodes) {
    const where = `${prefix}#${n.id}`
    const f = n.font
    const border = n.border
      ? (() => {
          const live = n.border.filter((b) => b.w > 0 && b.style !== 'none')
          const b = live[0]
          return `${live.length === 4 ? '' : `${live.length} 边 `}${b.w}${b.style === 'solid' ? '' : ` ${b.style === 'dashed' ? '虚线' : b.style}`} ${namer.color(b.color, 'border', where)}`
        })()
      : ''
    rows.push(
      `| ${[
        n.id,
        `${kindOf(n)}${n.label ? `「${n.label.slice(0, 24)}」` : ''}${n.ariaCurrent || n.ariaSelected === 'true' ? '（选中）' : ''}${n.disabled ? '（禁用）' : ''}${n.icon ? `（图标 ${n.icon.w}×${n.icon.h}）` : ''}`,
        `${r1(n.rect.w)}×${r1(n.rect.h)}`,
        n === root ? '根' : `${r1(n.rect.x - root.rect.x)}, ${r1(n.rect.y - root.rect.y)}`,
        n.padding.some((v) => v > 0) ? n.padding.join('/') : '',
        f ? `${namer.font(f.size, f.lineHeight, where)} · ${f.weight}${f.tabular ? ' · 等宽数字' : ''}` : '',
        f ? namer.color(f.color, 'text', where) : '',
        n.bg ? namer.color(n.bg, 'bg', where) : '',
        border,
        namer.radius(n.radius, where) ?? '',
        extras(n, namer, where),
      ]
        .map((c) => String(c ?? '').replace(/\|/g, '｜'))
        .join(' | ')} |`,
    )
  }
  return rows.join('\n')
}

export async function writeComponents({ browser, base, outDir, tokens, specs }) {
  mkdirSync(outDir, { recursive: true })
  const index = []
  for (const spec of specs) {
    const namer = new TokenNamer(tokens)
    const parts = [`# ${spec.title}`, '', `> ui.md §6：${spec.ui}`, '']
    let i = 0
    for (const v of spec.variants) {
      i++
      const st = byFile(v.from)
      const png = `${spec.id}--${i}.png`
      const { context, page } = await openState(browser, base, st)
      try {
        if (st.actions) {
          await st.actions(page, {})
          await settle(page, { skeleton: st.settle === 'skeleton' })
        }
        if (v.before) {
          await v.before(page)
          await page.waitForTimeout(400)
        }
        const data = await measureVariant(page, v.pick(page), join(outDir, png))
        const root = data.nodes[0]
        const tap =
          root && root.click
            ? `；可点区域 ${r1(root.rect.w)}×${r1(root.rect.h)}${root.rect.h < 44 ? '（低于 44）' : ''}`
            : ''
        parts.push(
          `## ${i}. ${v.name}`,
          '',
          `取自 [\`${st.segment}/${st.file}\`](../${st.segment}/${st.file}.md)${tap}`,
          '',
          `![${v.name}](${png})`,
          '',
        )
        parts.push(variantTable(data, namer, `变体 ${i} `), '')
        index.push({ spec, variant: v.name, ok: true })
      } catch (err) {
        parts.push(`## ${i}. ${v.name}`, '', `没量到：${String(err?.message ?? err).split('\n')[0]}`, '')
        index.push({ spec, variant: v.name, ok: false })
        console.log(`  ✗ ${spec.id} / ${v.name}: ${String(err?.message ?? err).split('\n')[0]}`)
      } finally {
        await context.close()
      }
    }
    parts.push('## 不是令牌的值', '')
    if (namer.deviations.size === 0) parts.push('没有。')
    else for (const [k, where] of namer.deviations) parts.push(`- ${k}（${[...where].join('、')}）`)
    parts.push('')
    writeFileSync(join(outDir, `${spec.id}.md`), parts.join('\n'))
  }
  return index
}
