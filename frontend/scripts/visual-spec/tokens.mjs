/**
 * The design tokens, read from src/styles/index.css (the one source), with the
 * Chinese names ui.md §3–§5 uses. Values found in a page are written as
 * `中文名 \`--token\``; a value that matches no token is written raw and
 * collected as a deviation.
 */
import { readFileSync } from 'node:fs'

/** Names for tokens whose comment in index.css does not give one. */
const NAMES = {
  '--color-white': '白',
  '--color-transparent': '透明',
  '--color-accent': '蓝',
  '--color-accent-strong': '蓝（深）',
  '--color-accent-soft': '蓝（浅）',
  '--color-attention': '琥珀',
  '--color-attention-soft': '琥珀底',
  '--color-attention-faint': '琥珀浅底',
  '--color-done': '绿',
  '--color-done-soft': '绿底',
  '--color-done-line': '绿边',
  '--color-payable': '橙（应付）',
  '--color-removed': '橙（删除）字',
  '--color-removed-soft': '橙（删除）底',
  '--color-ground': '底色',
  '--color-surface': '面',
  '--color-line': '边线',
  '--color-line-strong': '边线（强）',
  '--color-divider': '分隔线',
  '--color-muted': '中性底',
  '--color-ink': '墨',
  '--color-ink-2': '墨 2',
  '--color-ink-3': '墨 3',
  '--color-on-ink-muted': '深底次要字',
  '--text-display': '大字',
  '--text-title': '页面标题',
  '--text-section': '小节标题',
  '--text-body': '正文',
  '--text-secondary': '次要文字',
  '--text-label': '标签',
  '--text-nav': '导航字',
  '--radius-card': '卡片圆角',
  '--radius-control': '控件圆角',
  '--radius-tag': '标签圆角',
  '--radius-pill': '胶囊圆角',
  '--spacing-page': '页边距',
  '--spacing-card': '卡片内边距',
  '--spacing-gap': '卡片间距',
  '--spacing-target': '最小点击高度',
}

export function readTokens(cssPath) {
  const css = readFileSync(cssPath, 'utf8')
  const theme = css.slice(css.indexOf('@theme'), css.indexOf('@layer base'))
  const vars = {}
  for (const m of theme.matchAll(/(--[a-z0-9-]+)\s*:\s*([^;]+);/g)) vars[m[1]] = m[2].trim()
  const colors = []
  const texts = []
  const radii = []
  const spacing = []
  for (const [name, value] of Object.entries(vars)) {
    if (name.startsWith('--color-') && /^#[0-9a-f]{6}$/i.test(value)) {
      const member = /^--color-member-(\d)$/.exec(name)
      colors.push({ name, hex: value.toLowerCase(), label: NAMES[name] ?? (member ? `头像色 ${member[1]}` : name) })
    } else if (/^--text-[a-z]+$/.test(name)) {
      texts.push({
        name,
        size: parseFloat(value),
        lineHeight: parseFloat(vars[`${name}--line-height`] ?? '0'),
        label: NAMES[name] ?? name,
      })
    } else if (name.startsWith('--radius-')) {
      radii.push({ name, px: parseFloat(value), label: NAMES[name] ?? name })
    } else if (name.startsWith('--spacing-')) {
      spacing.push({ name, px: parseFloat(value), label: NAMES[name] ?? name })
    }
  }
  return { colors, texts, radii, spacing }
}

const hex2 = (n) => n.toString(16).padStart(2, '0')

/** `rgb(…)` / `rgba(…)` / `color(srgb …)` → { hex, alpha } or null for transparent. */
export function parseColor(css) {
  if (!css) return null
  let m = /rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)/.exec(css)
  let rgb
  let a = 1
  if (m) {
    rgb = [m[1], m[2], m[3]].map((v) => Math.round(Number(v)))
    if (m[4] !== undefined) a = m[4].endsWith('%') ? parseFloat(m[4]) / 100 : Number(m[4])
  } else {
    m = /color\(srgb\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)(?:\s*\/\s*([\d.]+))?\)/.exec(css)
    if (!m) return { raw: css, hex: null, alpha: 1 }
    rgb = [m[1], m[2], m[3]].map((v) => Math.round(Number(v) * 255))
    if (m[4] !== undefined) a = Number(m[4])
  }
  if (a === 0) return null
  return { hex: `#${rgb.map(hex2).join('')}`, alpha: Math.round(a * 100) / 100 }
}

export class TokenNamer {
  constructor(tokens) {
    this.t = tokens
    /** raw values that matched no token: value → [where] */
    this.deviations = new Map()
  }

  note(kind, value, where) {
    const key = `${kind}：${value}`
    if (!this.deviations.has(key)) this.deviations.set(key, new Set())
    this.deviations.get(key).add(where)
  }

  /** role: 'text' | 'bg' | 'border' */
  color(css, role, where) {
    const c = parseColor(css)
    if (!c) return null
    if (!c.hex) {
      this.note('颜色', c.raw, where)
      return c.raw
    }
    let candidates = this.t.colors.filter((x) => x.hex === c.hex)
    if (candidates.length > 1) {
      // #ffffff is both 面 (surfaces) and 白 (text on ink); #c9ced6 is 边线（强） and 深底次要字.
      const prefer =
        role === 'text' ? ['--color-white', '--color-on-ink-muted'] : ['--color-surface', '--color-line-strong']
      const p = candidates.find((x) => prefer.includes(x.name))
      if (p) candidates = [p]
    }
    const tok = candidates[0]
    const alpha = c.alpha < 1 ? ` ×${c.alpha}` : ''
    if (tok) return `${tok.label} \`${tok.name}\`${alpha}`
    this.note('颜色', `${c.hex}${alpha}`, where)
    return `\`${c.hex}\`${alpha}（无令牌）`
  }

  font(sizePx, lineHeightPx, where) {
    const tok = this.t.texts.find((x) => x.size === sizePx)
    const lh = Number.isFinite(lineHeightPx) ? Math.round(lineHeightPx * 10) / 10 : null
    if (!tok) {
      this.note('字号', `${sizePx}px`, where)
      return `${sizePx}px（无令牌）/${lh ?? 'normal'}`
    }
    if (lh !== null && Math.abs(lh - tok.lineHeight) > 0.5)
      return `${tok.label} \`${tok.name}\` ${sizePx}/${lh}（行高非令牌 ${tok.lineHeight}）`
    return `${tok.label} \`${tok.name}\` ${sizePx}/${tok.lineHeight}`
  }

  radius(px, where) {
    if (!px) return null
    if (px >= 999) return '圆形/全圆'
    const tok = this.t.radii.find((x) => x.px === px)
    if (tok) return `${tok.label} \`${tok.name}\` ${px}`
    this.note('圆角', `${px}px`, where)
    return `${px}（无令牌）`
  }

  /** A spacing number, with its token name when it is one of the four layout tokens. */
  space(px) {
    const tok = this.t.spacing.find((x) => x.px === px)
    return tok ? `${px}（${tok.label}）` : `${px}`
  }
}
