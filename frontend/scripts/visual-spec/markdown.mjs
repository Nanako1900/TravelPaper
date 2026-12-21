/**
 * Writes one page state's table (`<page>--<state>.md`) from the measured nodes.
 */

const r1 = (n) => (Math.round(n * 10) / 10).toString()
const cell = (s) =>
  s === null || s === undefined || s === '' ? '' : String(s).replace(/\|/g, '｜').replace(/\n/g, ' ')
const short = (s, n = 28) => (s.length > n ? `${s.slice(0, n)}…` : s)

const WEIGHTS = { 400: '常规', 500: '中', 600: '半粗', 700: '粗', 800: '特粗' }

/** What kind of thing a node is, in words. */
export function kindOf(n) {
  const tag = n.tag
  if (n.role === 'dialog' || tag === 'dialog') return '面板'
  if (tag === 'nav' || n.role === 'navigation') return '导航栏'
  if (n.role === 'tablist') return '分段切换'
  if (n.role === 'tab') return '分段/标签页'
  if (n.role === 'switch') return '开关'
  if (n.role === 'status' || n.role === 'alert') return '提示'
  if (tag === 'input') {
    if (n.type === 'checkbox' || n.type === 'radio') return '选项'
    if (n.type === 'file') return '文件选择'
    return '输入框'
  }
  if (tag === 'select') return '选择框'
  if (tag === 'textarea') return '多行输入'
  if (n.role === 'checkbox' || n.role === 'radio') return '选项'
  if (n.image) return '图片'
  const boxed = n.bg || n.border
  if (tag === 'button' || n.role === 'button' || tag === 'summary') return boxed ? '按钮' : '文字按钮'
  if (tag === 'a') return boxed ? '按钮样式的链接' : '链接'
  if (tag === 'label' && n.click) return '选项'
  if (n.heading) return `标题 h${n.heading}`
  if (tag === 'header') return '页头'
  if (boxed) {
    const b = n.border
    if (!n.bg && b && b.filter((x) => x.w > 0 && x.style !== 'none').length === 1 && n.rect.w >= 200)
      return b[2].w > 0 || b[0].w > 0 ? '列表行（带分隔线）' : '块（单边线）'
    if (n.radius >= 13 && n.radius <= 15 && n.border) return '卡片'
    if (n.rect.h <= 28 && n.label) return '标签'
    if (n.rect.w >= 300 && n.rect.h <= 2) return '分隔线'
    return n.label && n.rect.h < 80 ? '色块' : '块'
  }
  if (n.bgImage) return '背景图'
  if (n.font) return '文字'
  return '容器'
}

function describe(n) {
  const kind = kindOf(n)
  const bits = [kind]
  if (n.label) bits.push(`「${short(n.label)}」`)
  const flags = []
  if (n.ariaCurrent) flags.push('当前')
  if (n.ariaSelected === 'true') flags.push('选中')
  if (n.ariaSelected === 'false' && (n.role === 'tab' || n.role === 'switch' || n.role === 'checkbox'))
    flags.push('未选中')
  if (n.disabled) flags.push('禁用')
  if (n.icon) flags.push(`含图标 ${n.icon.w}×${n.icon.h}`)
  if (n.inlineRuns) flags.push('含行内强调')
  if (n.foldedTexts) flags.push(`内含 ${n.foldedTexts} 段文字未单列`)
  if (flags.length) bits.push(`（${flags.join('，')}）`)
  return bits.join('')
}

function insets(n, p) {
  if (!p) return ''
  const top = n.rect.y - p.rect.y
  const left = n.rect.x - p.rect.x
  const right = p.rect.x + p.rect.w - (n.rect.x + n.rect.w)
  return `#${p.id}：${r1(top)} / ${r1(left)} / ${r1(right)}`
}

function fromPrev(n, prev) {
  if (!prev || n.position?.self || prev.position?.self) return ''
  const pBottom = prev.rect.y + prev.rect.h
  const pRight = prev.rect.x + prev.rect.w
  if (pBottom <= n.rect.y + 0.5) return `↓${r1(n.rect.y - pBottom)}（#${prev.id}）`
  if (pRight <= n.rect.x + 0.5) return `→${r1(n.rect.x - pRight)}（#${prev.id}）`
  return `叠在 #${prev.id} 上`
}

/** The sibling right above (overlapping columns), else the one right to the left, else the last one. */
function nearestBefore(n, siblings) {
  if (!siblings.length) return null
  const overlapX = (a) => a.rect.x < n.rect.x + n.rect.w - 0.5 && n.rect.x < a.rect.x + a.rect.w - 0.5
  const above = siblings.filter((a) => a.rect.y + a.rect.h <= n.rect.y + 0.5 && overlapX(a))
  if (above.length) return above.reduce((b, a) => (a.rect.y + a.rect.h > b.rect.y + b.rect.h ? a : b))
  const overlapY = (a) => a.rect.y < n.rect.y + n.rect.h - 0.5 && n.rect.y < a.rect.y + a.rect.h - 0.5
  const left = siblings.filter((a) => a.rect.x + a.rect.w <= n.rect.x + 0.5 && overlapY(a))
  if (left.length) return left.reduce((b, a) => (a.rect.x + a.rect.w > b.rect.x + b.rect.w ? a : b))
  return siblings[siblings.length - 1]
}

function borderText(n, namer, where) {
  if (!n.border) return ''
  const sides = n.border
  const same = sides.every((s) => s.w === sides[0].w && s.color === sides[0].color && s.style === sides[0].style)
  const one = (s) =>
    `${s.w}${s.style === 'solid' ? '' : ` ${s.style === 'dashed' ? '虚线' : s.style}`} ${namer.color(s.color, 'border', where) ?? ''}`
  if (same) return one(sides[0])
  const names = ['上', '右', '下', '左']
  return sides
    .map((s, i) => (s.w > 0 && s.style !== 'none' ? `${names[i]} ${one(s)}` : null))
    .filter(Boolean)
    .join('；')
}

function fontText(n, namer, where) {
  if (!n.font) return ''
  const f = n.font
  const parts = [namer.font(f.size, f.lineHeight, where), WEIGHTS[f.weight] ?? f.weight]
  if (f.family === 'serif') parts.push('宋体')
  if (f.tabular) parts.push('等宽数字')
  if (f.align === 'center') parts.push('居中')
  if (f.align === 'right' || f.align === 'end') parts.push('右对齐')
  return parts.join(' · ')
}

function notes(n) {
  const bits = []
  if (n.repeat) {
    const r = n.repeat
    const gap = r.colGap !== null ? `列距 ${r.colGap}，` : ''
    const unit = r.direction === '横排' ? '间距' : '行间距'
    if (r.wrapper)
      bits.push(
        `它所在的一整块（${r.unit.w}×${r.unit.h}，从它开始的这一组元素）重复 ×${r.count}（${r.direction}，${gap}块与块之间 ${r.step}），后面几块结构相同、只量第一块`,
      )
    else bits.push(`重复 ×${r.count}（${r.direction}，${gap}${unit} ${r.step}），只量第一个`)
  }
  if (n.position) {
    const p = n.position
    const where = p.bottom !== 'auto' && p.top === 'auto' ? `吸底 bottom:${p.bottom}` : `top:${p.top}`
    if (p.self) bits.push(`${p.kind === 'sticky' ? '吸附（sticky）' : '固定（fixed）'}，${where}`)
  }
  if (n.scrollX) bits.push('可横滑')
  if (n.gap && (n.gap.row !== 'normal' || n.gap.col !== 'normal')) {
    const g = [n.gap.row, n.gap.col].filter((v) => v !== 'normal' && v !== '0px')
    if (g.length)
      bits.push(
        `${n.display.includes('grid') ? '网格' : n.flexDir === 'column' ? '纵向排列' : '横排'}间隔 ${[...new Set(g)].join('/')}`,
      )
  }
  if (n.outline) bits.push(`焦点环 ${n.outline.w} ${n.outline.color}，外扩 ${n.outline.offset}`)
  if (n.shadow) bits.push(`阴影 ${n.shadow}`)
  if (n.backdrop) bits.push(`背景模糊 ${n.backdrop}`)
  if (n.opacity !== null) bits.push(`不透明度 ${n.opacity}`)
  if (n.image && n.objectFit && n.objectFit !== 'fill') bits.push(`object-fit:${n.objectFit}`)
  if (n.bgImage) bits.push(n.bgImage === 'image' ? '背景是图片' : '背景是渐变')
  if (n.click && n.rect.h < 44 && !['input', 'select', 'textarea'].includes(n.tag))
    bits.push(`可点高度 ${r1(n.rect.h)} < 44`)
  const ra = n.radiusAll
  if (ra && new Set(ra).size > 1) bits.push(`四角圆角 ${ra.join('/')}`)
  return bits.join('；')
}

/**
 * @param state  the state definition (title, notes)
 * @param data   collectInPage's result
 * @param namer  a fresh TokenNamer for this page
 */
export function stateMarkdown({ state, data, namer, files, pinned, segmentTitle, annotateTop }) {
  const nodes = data.nodes
  const byId = new Map(nodes.map((n) => [n.id, n]))
  const lines = []
  lines.push(`# ${state.page} · ${state.stateTitle}`)
  lines.push('')
  lines.push(
    `> 段：${segmentTitle} · 网页路由 \`${state.route}\` · 视口 390×844 @2x · ${state.focus ? '只量页面里的一块，截它所在的那一屏' : state.fullPage === false ? '只截首屏' : '整页'}`,
  )
  if (state.how) lines.push(`> 怎么到这个状态：${state.how}`)
  lines.push('')
  lines.push(`![截图](${files.png}) ![标注](${files.annotated})`)
  if (annotateTop)
    lines.push(
      '',
      `> 页面高 ${data.doc.h}，标注图只画了顶部 ${annotateTop}（控制目录体积）；更下面的元素按表里的 x、y 在截图上找。`,
    )
  lines.push('')
  lines.push(
    '| # | 元素 | x | y | 宽 | 高 | 距父（上/左/右） | 距前一个 | 内边距 上/右/下/左 | 字（令牌 字号/行高 · 字重） | 字色 | 背景 | 边线 | 圆角 | 备注 |',
  )
  lines.push('|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|')
  const seen = new Map()
  for (const n of nodes) {
    const where = `#${n.id}`
    const parent = n.parent >= 0 ? byId.get(n.parent + 1) : null
    const key = parent ? parent.id : 0
    const siblings = seen.get(key) ?? []
    const prev = nearestBefore(n, siblings)
    siblings.push(n)
    seen.set(key, siblings)
    const pad = n.padding.some((v) => v > 0) ? n.padding.map((v) => namer.space(v)).join('/') : ''
    const row = [
      n.id,
      describe(n),
      r1(n.rect.x),
      r1(n.rect.y),
      r1(n.rect.w),
      r1(n.rect.h),
      insets(n, parent),
      fromPrev(n, prev),
      pad,
      fontText(n, namer, where),
      n.font ? namer.color(n.font.color, 'text', where) : '',
      n.bg ? namer.color(n.bg, 'bg', where) : '',
      borderText(n, namer, where),
      namer.radius(n.radius, where) ?? '',
      notes(n),
    ]
    lines.push(`| ${row.map(cell).join(' | ')} |`)
  }
  if (data.omitted) lines.push(`\n表里省略了后面 ${data.omitted} 个元素（结构与上面相同的部分），看整页截图。`)
  lines.push('')
  lines.push('## 布局与交互')
  lines.push('')
  for (const s of layoutSentences(nodes, data, pinned)) lines.push(`- ${s}`)
  for (const s of state.notes ?? []) lines.push(`- ${s}`)
  lines.push('')
  lines.push('## 不是令牌的值')
  lines.push('')
  if (namer.deviations.size === 0) lines.push('没有：这一页的颜色、字号、圆角都对得上令牌。')
  else {
    lines.push('这些值在 `index.css` 里没有对应的令牌，照数字做，或者先确认是不是网页版的偏差。')
    lines.push('')
    for (const [k, where] of namer.deviations)
      lines.push(`- ${k}（${[...where].slice(0, 8).join('、')}${where.size > 8 ? ' …' : ''}）`)
  }
  lines.push('')
  return lines.join('\n')
}

function layoutSentences(nodes, data, pinned) {
  const out = []
  const tops = nodes.filter((n) => n.parent < 0 || !nodes[n.parent])
  const lefts = tops.filter((n) => n.rect.w < 390).map((n) => Math.round(n.rect.x))
  const commonLeft = mode(lefts)
  if (commonLeft !== null) out.push(`页面内容最常见的左边距 ${commonLeft}（页边距令牌是 20）。页面总高 ${data.doc.h}。`)
  const cards = nodes.filter((n) => kindOf(n) === '卡片')
  if (cards.length) {
    // two cards of the same parent with nothing measured between them
    const gaps = []
    for (let i = 1; i < cards.length; i++) {
      const a = cards[i - 1]
      const b = cards[i]
      const between = nodes.some(
        (x) => x.parent === a.parent && x.id > a.id && x.id < b.id && x.rect.y >= a.rect.y + a.rect.h - 0.5,
      )
      if (!between && a.parent === b.parent && Math.abs(a.rect.x - b.rect.x) < 1 && b.rect.y > a.rect.y + a.rect.h)
        gaps.push(Math.round((b.rect.y - a.rect.y - a.rect.h) * 10) / 10)
    }
    out.push(
      `卡片 ${cards.length} 张（${cards.map((c) => `#${c.id}`).join('、')}）${gaps.length ? `；直接相邻（中间没有标题等）的卡片间距 ${[...new Set(gaps)].join('、')}` : ''}。`,
    )
  }
  const stuck = nodes.filter((n) => n.position?.self)
  if (stuck.length)
    out.push(
      `${stuck.map((n) => `#${n.id}`).join('、')} 是吸附/固定的（见备注）${pinned ? '；整页截图里把它们放回了滚到底时的位置' : ''}。`,
    )
  const scrollers = nodes.filter((n) => n.scrollX)
  if (scrollers.length)
    out.push(`${scrollers.map((n) => `#${n.id}`).join('、')} 可以横向滑动，超出的部分在截图里被裁掉。`)
  const small = nodes.filter((n) => n.click && n.rect.h < 44 && !['input', 'select', 'textarea'].includes(n.tag))
  if (small.length)
    out.push(`可点区域低于 44 的：${small.map((n) => `#${n.id}`).join('、')}（原生实现应把点击区扩到 44）。`)
  return out
}

function mode(arr) {
  if (!arr.length) return null
  const c = new Map()
  for (const v of arr) c.set(v, (c.get(v) ?? 0) + 1)
  return [...c.entries()].sort((a, b) => b[1] - a[1] || a[0] - b[0])[0][0]
}
