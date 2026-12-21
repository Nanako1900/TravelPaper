/**
 * Runs inside the page (passed to `page.evaluate`, so it must not close over
 * anything). Picks the meaningful elements of the page and measures them.
 *
 * Meaningful: has its own text, its own background or border, an image, is
 * clickable, or is a landmark (navigation, dialog). Pure wrappers are skipped;
 * inline runs of text fold into their block; a text that fills a clickable or
 * a tag folds into it. Of three or more siblings with the same structure
 * (timeline rows, photo tiles, list rows) only the first is measured and the
 * rest are counted, with the step between them.
 *
 * Coordinates are CSS pixels in the page (= iOS points), measured at scroll 0.
 */
export function collectInPage(opts) {
  const { scope, maxNodes, includeRoot = false } = opts
  const root = scope ? [...document.querySelectorAll(scope)].pop() : document.body
  if (!root) return { nodes: [], error: `scope ${scope} not found` }

  const CLICK_ROLES = new Set(['button', 'link', 'tab', 'switch', 'checkbox', 'radio', 'menuitem', 'option'])
  const sx = window.scrollX
  const sy = window.scrollY

  const visible = (el, cs, r) => {
    if (cs.display === 'none' || cs.visibility === 'hidden' || Number(cs.opacity) === 0) return false
    if (r.width < 1 || r.height < 1) return false
    // scrolled out sideways (the rest of a carousel or a chip row): not on screen
    if (r.left >= window.innerWidth - 0.5 || r.right <= 0.5) return false
    // clipped away by a screen-reader-only class
    if (cs.position === 'absolute' && r.width <= 1 && r.height <= 1) return false
    if (cs.clip === 'rect(0px, 0px, 0px, 0px)' || cs.clipPath === 'inset(50%)') return false
    return true
  }
  const alpha = (c) => {
    if (!c || c === 'transparent') return 0
    const m = /rgba?\(([^)]+)\)/.exec(c)
    if (!m) return 1
    const parts = m[1].split(/[,/\s]+/).filter(Boolean)
    return parts.length >= 4 ? parseFloat(parts[3]) : 1
  }
  const ownText = (el) => {
    let t = ''
    for (const n of el.childNodes) if (n.nodeType === 3) t += n.textContent
    return t.replace(/\s+/g, ' ').trim()
  }
  const isClickable = (el) => {
    const tag = el.tagName.toLowerCase()
    if (tag === 'a' && el.hasAttribute('href')) return true
    if (['button', 'input', 'select', 'textarea', 'summary'].includes(tag)) return true
    const role = el.getAttribute('role')
    if (role && CLICK_ROLES.has(role)) return true
    if (tag === 'label' && el.querySelector('input,select,textarea')) return true
    return false
  }
  const hasBorder = (cs) =>
    ['Top', 'Right', 'Bottom', 'Left'].some(
      (s) =>
        parseFloat(cs[`border${s}Width`]) > 0 && cs[`border${s}Style`] !== 'none' && alpha(cs[`border${s}Color`]) > 0,
    )
  const isInline = (cs) => cs.display === 'inline' || cs.display === 'contents'

  /** The signature of an element's structure, to find repeated siblings. */
  const sig = (el) => {
    const kids = [...el.children].map((c) => c.tagName).join(',')
    return `${el.tagName}|${typeof el.className === 'string' ? el.className.replace(/\b(aria|data)-\S+/g, '') : ''}|${kids}`
  }

  // 1. Mark repeated siblings: of ≥3 consecutive siblings with the same signature, keep the first.
  const skipped = new Set()
  const repeats = new Map()
  const walkRepeats = (el) => {
    const kids = [...el.children]
    let i = 0
    while (i < kids.length) {
      const s = sig(kids[i])
      let j = i + 1
      while (j < kids.length && sig(kids[j]) === s) j++
      const run = kids.slice(i, j).filter((k) => {
        const r = k.getBoundingClientRect()
        return r.width > 0 && r.height > 0
      })
      const minRun = /^(LI|A|BUTTON|IMG)$/.test(kids[i].tagName) || kids[i].children.length > 0 ? 3 : 4
      if (run.length >= minRun) {
        const a = run[0].getBoundingClientRect()
        const b = run[1].getBoundingClientRect()
        const horizontal = Math.abs(a.top - b.top) < 2
        const step = horizontal ? b.left - a.right : b.top - a.bottom
        let rowsCols = ''
        if (!horizontal && Math.abs(a.left - b.left) > 2) rowsCols = 'grid'
        const tops = new Set(run.map((k) => Math.round(k.getBoundingClientRect().top)))
        const lefts = new Set(run.map((k) => Math.round(k.getBoundingClientRect().left)))
        if (tops.size > 1 && lefts.size > 1) rowsCols = `网格 ${lefts.size} 列 × ${tops.size} 行`
        repeats.set(run[0], {
          count: run.length,
          direction: rowsCols || (horizontal ? '横排' : '竖排'),
          step: Math.round(step * 10) / 10,
          colGap: lefts.size > 1 && tops.size > 1 ? Math.round((b.left - a.right) * 10) / 10 : null,
          unit: { w: Math.round(a.width * 10) / 10, h: Math.round(a.height * 10) / 10 },
          wrapper: false,
        })
        for (const k of run.slice(1)) skipped.add(k)
      }
      i = j
    }
    for (const k of kids) if (!skipped.has(k)) walkRepeats(k)
  }
  walkRepeats(root)

  // 2. Candidates in document order.
  const out = []
  const byEl = new Map()
  const visit = (el, parentNode, parentBg, inherited = null) => {
    // a repeated wrapper hands its count to the first meaningful element inside it
    const own = repeats.get(el)
    const pendingRepeat = own ?? inherited
    if (skipped.has(el)) return
    const tag = el.tagName.toLowerCase()
    if (['script', 'style', 'template', 'noscript', 'br'].includes(tag)) return
    const cs = getComputedStyle(el)
    const r = el.getBoundingClientRect()
    if (cs.display === 'none') return
    const isSvg = tag === 'svg'
    if (!visible(el, cs, r) && cs.display !== 'contents') {
      // an element of size 0 can still have visible children (e.g. display:contents)
      if (r.width < 1 && r.height < 1 && cs.overflow === 'visible') {
        for (const c of el.children) visit(c, parentNode, parentBg, pendingRepeat)
      }
      return
    }
    const bgA = alpha(cs.backgroundColor)
    const ownBg = bgA > 0 && cs.backgroundColor !== parentBg
    const bgImage = cs.backgroundImage !== 'none' && tag !== 'select'
    const border = hasBorder(cs)
    const click = isClickable(el)
    const text = ownText(el)
    const image = tag === 'img' || tag === 'canvas' || tag === 'video'
    const landmark =
      ['nav', 'dialog', 'header', 'footer'].includes(tag) ||
      ['dialog', 'navigation', 'tablist', 'status', 'alert'].includes(el.getAttribute('role') ?? '')
    const inline = isInline(cs)
    const meaningful =
      !isSvg &&
      (click || ownBg || bgImage || border || image || landmark || (text && !inline) || cs.position === 'fixed')
    let node = parentNode
    if (meaningful) {
      node = {
        el,
        tag,
        click,
        text,
        image,
        landmark,
        ownBg,
        border,
        inline,
        parent: parentNode,
        children: [],
        rect: { x: r.left + sx, y: r.top + sy, w: r.width, h: r.height },
        // handed down from a wrapper that is not listed itself: the whole wrapper repeats
        repeat: pendingRepeat ? { ...pendingRepeat, wrapper: !own } : null,
      }
      // fixed / sticky ancestors
      out.push(node)
      byEl.set(el, node)
      if (parentNode) parentNode.children.push(node)
    } else if (text && inline && parentNode) {
      // inline run of text (bold part, link-less span) folds into its block
      parentNode.inlineRuns = (parentNode.inlineRuns ?? 0) + 1
    }
    if (isSvg) {
      if (parentNode) parentNode.icon = parentNode.icon ?? { w: Math.round(r.width), h: Math.round(r.height) }
      return
    }
    const nextBg = bgA > 0 ? cs.backgroundColor : parentBg
    let handOn = meaningful ? null : pendingRepeat
    for (const c of el.children) {
      const before = out.length
      visit(c, node, nextBg, handOn)
      if (out.length > before) handOn = null
    }
  }
  const bodyBg = getComputedStyle(document.body).backgroundColor
  if (includeRoot) {
    const pBg = root.parentElement ? getComputedStyle(root.parentElement).backgroundColor : bodyBg
    visit(root, null, alpha(pBg) > 0 ? pBg : bodyBg)
  } else for (const c of root.children) visit(c, null, bodyBg)

  // 3. Fold a text-only node into its parent when it is the parent's whole text
  //    and the parent is a control or a small tag (button label, chip, link).
  const textOnly = (n) => n.text && !n.click && !n.ownBg && !n.border && !n.image && !n.landmark
  const removed = new Set()
  for (const n of out) {
    const p = n.parent
    if (!p || !textOnly(n)) continue
    const pText = (p.el.innerText ?? '').replace(/\s+/g, ' ').trim()
    const nText = (n.el.innerText ?? '').replace(/\s+/g, ' ').trim()
    const meaningfulKids = p.children.filter((k) => !removed.has(k))
    if ((p.click || p.ownBg || p.border) && meaningfulKids.length === 1 && pText === nText) {
      p.textEl = n.el
      p.text = p.text || n.text
      removed.add(n)
      p.children = p.children.filter((k) => k !== n)
      for (const k of n.children) {
        k.parent = p
        p.children.push(k)
      }
    }
  }
  let nodes = out.filter((n) => !removed.has(n))

  // 4. Too many: drop text-only leaves deep inside repeated blocks first, then
  //    the smallest text-only leaves, until the table fits.
  const isLeafText = (n) => textOnly(n) && n.children.length === 0
  if (nodes.length > maxNodes) {
    const ranked = nodes
      .filter(isLeafText)
      .map((n) => {
        let depth = 0
        for (let p = n.parent; p; p = p.parent) depth++
        return { n, score: depth * 1000 - (n.rect.w * n.rect.h) / 100 }
      })
      .sort((a, b) => b.score - a.score)
    const drop = new Set()
    for (const { n } of ranked) {
      if (nodes.length - drop.size <= maxNodes) break
      drop.add(n)
      if (n.parent) n.parent.foldedTexts = (n.parent.foldedTexts ?? 0) + 1
    }
    nodes = nodes.filter((n) => !drop.has(n))
  }
  const omitted = Math.max(0, nodes.length - maxNodes)
  nodes = nodes.slice(0, maxNodes)

  // 5. Measure.
  const px = (v) => Math.round(parseFloat(v) * 10) / 10
  const label = (n) => {
    const el = n.el
    const aria = el.getAttribute('aria-label')
    if (n.tag === 'input' || n.tag === 'textarea' || n.tag === 'select') {
      const id = el.id
      const lab = id ? document.querySelector(`label[for="${CSS.escape(id)}"]`) : null
      const v = n.tag === 'select' ? el.selectedOptions?.[0]?.textContent : el.value
      return `${aria ?? lab?.textContent?.trim() ?? el.getAttribute('placeholder') ?? ''}${v ? ` = ${v}` : ''}`
    }
    if (n.image) return el.getAttribute('alt') ?? ''
    const t = (el.innerText ?? '').replace(/\s+/g, ' ').trim()
    return aria && (!t || n.icon) ? `${aria}${t && t !== aria ? `｜${t}` : ''}` : t
  }
  const result = nodes.map((n) => {
    const el = n.el
    const cs = getComputedStyle(el)
    const tEl = n.textEl ?? el
    const ts = getComputedStyle(tEl)
    let pos = null
    for (let a = el; a && a !== document.body; a = a.parentElement) {
      const p = getComputedStyle(a).position
      if (p === 'fixed' || p === 'sticky') {
        pos = { kind: p, self: a === el, top: getComputedStyle(a).top, bottom: getComputedStyle(a).bottom }
        break
      }
    }
    let scrollX = false
    if (['auto', 'scroll'].includes(cs.overflowX) && el.scrollWidth > el.clientWidth + 1) scrollX = true
    const hasText = !!(n.text || n.textEl || (n.click && (el.innerText ?? '').trim()))
    return {
      id: 0,
      parent: n.parent ? nodes.indexOf(n.parent) : -1,
      tag: n.tag,
      role: el.getAttribute('role'),
      type: el.getAttribute('type'),
      heading: /^h[1-6]$/.test(n.tag) ? Number(n.tag[1]) : null,
      click: n.click,
      image: n.image,
      landmark: n.landmark,
      ariaCurrent: el.getAttribute('aria-current'),
      ariaSelected:
        el.getAttribute('aria-selected') ?? el.getAttribute('aria-pressed') ?? el.getAttribute('aria-checked'),
      disabled: el.disabled === true || el.getAttribute('aria-disabled') === 'true',
      label: label(n).slice(0, 80),
      rect: {
        x: Math.round(n.rect.x * 10) / 10,
        y: Math.round(n.rect.y * 10) / 10,
        w: Math.round(n.rect.w * 10) / 10,
        h: Math.round(n.rect.h * 10) / 10,
      },
      padding: [cs.paddingTop, cs.paddingRight, cs.paddingBottom, cs.paddingLeft].map(px),
      gap: cs.display.includes('flex') || cs.display.includes('grid') ? { row: cs.rowGap, col: cs.columnGap } : null,
      display: cs.display,
      flexDir: cs.flexDirection,
      font: hasText
        ? {
            size: px(ts.fontSize),
            lineHeight: ts.lineHeight === 'normal' ? null : px(ts.lineHeight),
            weight: ts.fontWeight,
            color: ts.color,
            family: ts.fontFamily.includes('Serif') || ts.fontFamily.includes('Song') ? 'serif' : 'sans',
            tabular: ts.fontVariantNumeric.includes('tabular'),
            align: ts.textAlign,
            letterSpacing: ts.letterSpacing,
          }
        : null,
      bg: n.ownBg ? cs.backgroundColor : null,
      bgImage: cs.backgroundImage !== 'none' ? (cs.backgroundImage.startsWith('url') ? 'image' : 'gradient') : null,
      border: n.border
        ? ['Top', 'Right', 'Bottom', 'Left'].map((s) => ({
            w: px(cs[`border${s}Width`]),
            style: cs[`border${s}Style`],
            color: cs[`border${s}Color`],
          }))
        : null,
      // a radius of half the short side or more draws a full round end: say so instead of the number
      radius: (() => {
        const rr = px(cs.borderTopLeftRadius)
        const half = Math.min(n.rect.w, n.rect.h) / 2
        return rr > 0 && rr >= half - 0.5 && ![22, 14, 10, 6].includes(rr) ? 9999 : rr
      })(),
      radiusAll: [
        cs.borderTopLeftRadius,
        cs.borderTopRightRadius,
        cs.borderBottomRightRadius,
        cs.borderBottomLeftRadius,
      ].map(px),
      shadow: cs.boxShadow !== 'none' ? cs.boxShadow : null,
      outline:
        cs.outlineStyle !== 'none' && parseFloat(cs.outlineWidth) > 0
          ? { w: px(cs.outlineWidth), color: cs.outlineColor, offset: px(cs.outlineOffset) }
          : null,
      backdrop: cs.backdropFilter && cs.backdropFilter !== 'none' ? cs.backdropFilter : null,
      opacity: Number(cs.opacity) < 1 ? Number(cs.opacity) : null,
      icon: n.icon ?? null,
      inlineRuns: n.inlineRuns ?? 0,
      foldedTexts: n.foldedTexts ?? 0,
      repeat: n.repeat,
      position: pos,
      scrollX,
      objectFit: n.image ? cs.objectFit : null,
    }
  })
  result.forEach((r, i) => (r.id = i + 1))
  window.__specEls = nodes.map((n) => n.el)
  return {
    nodes: result,
    omitted,
    doc: { w: document.documentElement.scrollWidth, h: document.documentElement.scrollHeight },
    bodyBg,
  }
}

/**
 * Draws numbered boxes over the measured nodes (removed again by `clearAnnotations`).
 * Labels are placed above-left of their box, moved inside or sideways when they
 * would cover another label.
 */
export function annotateInPage(nodes) {
  const COLORS = ['#e11d48', '#2563eb', '#16a34a', '#9333ea', '#ea580c', '#0891b2']
  const layer = document.createElement('div')
  layer.id = '__spec_annotations'
  const docH = document.documentElement.scrollHeight
  layer.style.cssText = `position:absolute;left:0;top:0;width:100%;height:${docH}px;pointer-events:none;z-index:2147483647;`
  const placed = []
  const overlaps = (a, b) => a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h
  for (const n of nodes) {
    const color = COLORS[(n.id - 1) % COLORS.length]
    const { x, y, w, h } = n.drawRect ?? n.rect
    const box = document.createElement('div')
    box.style.cssText = `position:absolute;left:${x}px;top:${y}px;width:${w}px;height:${h}px;outline:1.5px solid ${color};outline-offset:-1px;`
    layer.appendChild(box)
    const text = String(n.id)
    const lw = 6 + text.length * 7
    const lh = 14
    const candidates = [
      { x, y: y - lh },
      { x, y },
      { x: x + w - lw, y },
      { x: x + w - lw, y: y - lh },
      { x: x - lw, y },
      { x, y: y + h },
    ]
    let spot = null
    for (let shift = 0; shift < 12 && !spot; shift++) {
      for (const c of candidates) {
        const cand = {
          x: Math.max(0, Math.min(c.x + shift * lw, document.documentElement.clientWidth - lw)),
          y: Math.max(0, c.y),
          w: lw,
          h: lh,
        }
        if (!placed.some((p) => overlaps(p, cand))) {
          spot = cand
          break
        }
      }
    }
    spot = spot ?? { x: Math.max(0, x), y: Math.max(0, y), w: lw, h: lh }
    placed.push(spot)
    const tag = document.createElement('div')
    tag.textContent = text
    tag.style.cssText = `position:absolute;left:${spot.x}px;top:${spot.y}px;width:${lw}px;height:${lh}px;background:${color};color:#fff;font:700 10px/14px -apple-system,sans-serif;text-align:center;border-radius:3px;`
    layer.appendChild(tag)
  }
  document.body.appendChild(layer)
}

export function clearAnnotations() {
  document.getElementById('__spec_annotations')?.remove()
}

/**
 * Before a full-page picture: sticky things go back into the flow (where they
 * sit once scrolled to the end) and fixed things to the bottom or top of the
 * document, so the stitched picture shows them once, where a reader expects.
 * Returns what moved, for the table to say so.
 */
export function pinForFullPage() {
  const moved = []
  const docH = document.documentElement.scrollHeight
  const vh = window.innerHeight
  for (const el of document.querySelectorAll('body *')) {
    const cs = getComputedStyle(el)
    if (cs.position !== 'fixed' && cs.position !== 'sticky') continue
    if (el.closest('#__spec_annotations')) continue
    if (el.parentElement?.closest('[data-spec-pinned]')) continue
    const r = el.getBoundingClientRect()
    if (r.width < 1 || r.height < 1) continue
    if (cs.position === 'sticky') {
      el.dataset.specPinned = 'sticky'
      el.style.setProperty('position', 'relative', 'important')
      el.style.setProperty('top', 'auto', 'important')
      el.style.setProperty('bottom', 'auto', 'important')
      moved.push('sticky')
    } else {
      // fixed: anchored at the bottom when its box is in the lower half of the viewport
      const atBottom = r.top > vh / 2
      el.dataset.specPinned = 'fixed'
      const wantTop = atBottom ? docH - (vh - r.top) : r.top
      el.style.setProperty('position', 'absolute', 'important')
      el.style.setProperty('top', `${wantTop}px`, 'important')
      el.style.setProperty('bottom', 'auto', 'important')
      el.style.setProperty('left', `${r.left}px`, 'important')
      el.style.setProperty('right', 'auto', 'important')
      el.style.setProperty('width', `${r.width}px`, 'important')
      // the containing block may not be the document: correct by what we got
      const now = el.getBoundingClientRect()
      el.style.setProperty('top', `${wantTop + (wantTop - (now.top + window.scrollY))}px`, 'important')
      el.style.setProperty('left', `${r.left + (r.left - now.left)}px`, 'important')
      moved.push('fixed')
    }
  }
  return moved
}

/** Where the measured nodes are now (after `pinForFullPage`), in document pixels. */
export function rectsInPage() {
  return (window.__specEls ?? []).map((el) => {
    const r = el.getBoundingClientRect()
    return { x: r.left + window.scrollX, y: r.top + window.scrollY, w: r.width, h: r.height }
  })
}
