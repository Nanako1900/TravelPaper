/**
 * Cover pictures for looking at 今天's hero in `npm run dev` (mocks/devCover.ts).
 * Drawn here from shapes — never a real photo: a very bright snowy morning, a
 * dark night street and a busy market, the three cases the hero's text must
 * survive. 1200×800 SVG, built from a seeded generator so every run is the same.
 */
export type CoverKind = 'bright' | 'dark' | 'busy'

const W = 1200
const H = 800

function seeded(seed: number) {
  let s = seed
  return () => {
    s = (s * 1664525 + 1013904223) % 4294967296
    return s / 4294967296
  }
}

function svg(defs: string, body: string): string {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}"><defs>${defs}</defs>${body}</svg>`
}

/** A ridge line across the picture, as a closed path down to the bottom edge. */
function ridge(rand: () => number, base: number, amp: number, step: number): string {
  let d = `M0 ${H} L0 ${base}`
  for (let x = 0; x <= W; x += step) d += ` L${x} ${Math.round(base - rand() * amp)}`
  return `${d} L${W} ${H} Z`
}

function bright(): string {
  const r = seeded(7)
  const defs =
    '<linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#dcebf8"/><stop offset="0.55" stop-color="#f7fbff"/><stop offset="1" stop-color="#ffffff"/></linearGradient>' +
    '<radialGradient id="sun" cx="0.72" cy="0.22" r="0.35"><stop offset="0" stop-color="#ffffff"/><stop offset="1" stop-color="#ffffff" stop-opacity="0"/></radialGradient>' +
    '<linearGradient id="lake" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#e9f1f8"/><stop offset="1" stop-color="#cfdeec"/></linearGradient>'
  const clouds = Array.from({ length: 9 }, () => {
    const x = Math.round(r() * W)
    const y = Math.round(60 + r() * 220)
    return `<ellipse cx="${x}" cy="${y}" rx="${Math.round(90 + r() * 140)}" ry="${Math.round(18 + r() * 26)}" fill="#ffffff" opacity="0.85"/>`
  }).join('')
  return svg(
    defs,
    `<rect width="${W}" height="${H}" fill="url(#sky)"/><rect width="${W}" height="${H}" fill="url(#sun)"/>${clouds}` +
      `<path d="${ridge(r, 470, 170, 60)}" fill="#e4ebf2"/>` +
      `<path d="${ridge(r, 540, 90, 40)}" fill="#f2f6fa"/>` +
      `<rect y="590" width="${W}" height="210" fill="url(#lake)"/>` +
      `<path d="${ridge(r, 640, 30, 30)}" fill="#fbfdff"/>`,
  )
}

function dark(): string {
  const r = seeded(11)
  const defs =
    '<linearGradient id="night" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#03050a"/><stop offset="1" stop-color="#121a2b"/></linearGradient>' +
    '<radialGradient id="lamp"><stop offset="0" stop-color="#ffd58a" stop-opacity="0.9"/><stop offset="1" stop-color="#ffd58a" stop-opacity="0"/></radialGradient>' +
    '<linearGradient id="street" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0b0f18"/><stop offset="1" stop-color="#05070b"/></linearGradient>'
  const stars = Array.from(
    { length: 40 },
    () =>
      `<circle cx="${Math.round(r() * W)}" cy="${Math.round(r() * 220)}" r="${(0.8 + r() * 1.4).toFixed(1)}" fill="#c9d4ff" opacity="${(0.3 + r() * 0.5).toFixed(2)}"/>`,
  ).join('')
  let buildings = ''
  for (let x = -20; x < W;) {
    const w = Math.round(90 + r() * 130)
    const top = Math.round(180 + r() * 220)
    buildings += `<rect x="${x}" y="${top}" width="${w}" height="${H - top}" fill="#070a11"/>`
    for (let wy = top + 24; wy < 580; wy += 34)
      for (let wx = x + 14; wx < x + w - 18; wx += 26)
        if (r() < 0.16)
          buildings += `<rect x="${wx}" y="${wy}" width="12" height="16" fill="#f3c56b" opacity="${(0.5 + r() * 0.5).toFixed(2)}"/>`
    x += w + Math.round(r() * 12)
  }
  const lamps = [150, 470, 790, 1110]
    .map(
      (x) =>
        `<rect x="${x - 2}" y="470" width="4" height="170" fill="#111620"/><circle cx="${x}" cy="470" r="90" fill="url(#lamp)"/>`,
    )
    .join('')
  return svg(
    defs,
    `<rect width="${W}" height="${H}" fill="url(#night)"/>${stars}${buildings}` +
      `<rect y="620" width="${W}" height="180" fill="url(#street)"/>${lamps}` +
      `<rect y="700" width="${W}" height="4" fill="#ffd58a" opacity="0.18"/>`,
  )
}

function busy(): string {
  const r = seeded(23)
  const colors = [
    '#e4572e',
    '#f3a712',
    '#29335c',
    '#a8c686',
    '#669bbc',
    '#ffffff',
    '#1b998b',
    '#ed217c',
    '#2d3047',
    '#fffd82',
  ]
  const pick = () => colors[Math.floor(r() * colors.length)] ?? '#ffffff'
  const defs =
    '<linearGradient id="day" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#7fb8e6"/><stop offset="1" stop-color="#d8ecf7"/></linearGradient>'
  let body = `<rect width="${W}" height="${H}" fill="url(#day)"/>`
  // Banners and wires across the sky.
  for (let i = 0; i < 6; i++) {
    const y = 40 + i * 34
    body += `<path d="M0 ${y} Q600 ${y + 60} ${W} ${y}" stroke="#2d3047" stroke-width="2" fill="none"/>`
    for (let x = 20; x < W; x += 46)
      body += `<path d="M${x} ${y + 14} l18 0 l-9 22 Z" fill="${pick()}" transform="translate(0 ${Math.round(Math.sin(x / 190) * 20)})"/>`
  }
  // Stalls: striped awnings, crates of colour, signs.
  for (let x = 0; x < W;) {
    const w = Math.round(110 + r() * 90)
    const top = Math.round(300 + r() * 70)
    const a = pick()
    const b = pick()
    for (let s = 0; s < w; s += 18)
      body += `<rect x="${x + s}" y="${top}" width="9" height="46" fill="${a}"/><rect x="${x + s + 9}" y="${top}" width="9" height="46" fill="${b}"/>`
    body += `<rect x="${x}" y="${top + 46}" width="${w}" height="${H - top}" fill="${pick()}" opacity="0.9"/>`
    for (let cy = top + 70; cy < H; cy += 40)
      for (let cx = x + 6; cx < x + w - 20; cx += 26)
        body += `<circle cx="${cx + 10}" cy="${cy}" r="${Math.round(7 + r() * 7)}" fill="${pick()}"/>`
    body += `<rect x="${x + 12}" y="${top - 52}" width="${Math.round(w * 0.6)}" height="30" rx="4" fill="${pick()}"/>`
    x += w + 6
  }
  return svg(defs, body)
}

const draw: Record<CoverKind, () => string> = { bright, dark, busy }

export function coverSvg(kind: CoverKind): Uint8Array {
  return new TextEncoder().encode(draw[kind]())
}

/**
 * 配图 for items of the 示例之旅 (the item detail's pictures): a riverside inn
 * by day, its room, and a museum hall. Drawn from shapes like the covers —
 * never a real photo. 800×600 SVG.
 */
export type PlacePictureKind = 'inn' | 'room' | 'museum'

const PW = 800
const PH = 600

function placeSvgText(defs: string, body: string): string {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${PW}" height="${PH}" viewBox="0 0 ${PW} ${PH}"><defs>${defs}</defs>${body}</svg>`
}

function inn(): string {
  const r = seeded(31)
  const defs =
    '<linearGradient id="s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#9cc7e8"/><stop offset="1" stop-color="#e8f2f8"/></linearGradient>' +
    '<linearGradient id="w" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#5f8fa8"/><stop offset="1" stop-color="#2f566b"/></linearGradient>'
  let ripples = ''
  for (let i = 0; i < 18; i++)
    ripples += `<rect x="${Math.round(r() * PW)}" y="${Math.round(470 + r() * 120)}" width="${Math.round(30 + r() * 60)}" height="3" fill="#cfe3ee" opacity="0.6"/>`
  let windows = ''
  for (let x = 250; x < 540; x += 58) windows += `<rect x="${x}" y="300" width="34" height="40" fill="#f6d68f"/>`
  return placeSvgText(
    defs,
    `<rect width="${PW}" height="${PH}" fill="url(#s)"/>` +
      `<path d="M0 360 L120 250 L260 330 L420 220 L600 320 L800 240 L800 460 L0 460 Z" fill="#7ea27a"/>` +
      `<rect x="220" y="270" width="360" height="190" fill="#8b5e3c"/>` +
      `<path d="M200 275 L400 180 L600 275 Z" fill="#3d3a36"/>${windows}` +
      `<rect x="380" y="380" width="40" height="80" fill="#3d2a1c"/>` +
      `<rect y="450" width="${PW}" height="150" fill="url(#w)"/>${ripples}`,
  )
}

function room(): string {
  const defs =
    '<linearGradient id="l" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#f5ead4"/><stop offset="1" stop-color="#e2d3b4"/></linearGradient>'
  return placeSvgText(
    defs,
    `<rect width="${PW}" height="${PH}" fill="url(#l)"/>` +
      `<rect x="470" y="70" width="250" height="200" fill="#bcd9ea" stroke="#8b6a45" stroke-width="10"/>` +
      `<rect y="420" width="${PW}" height="180" fill="#c9b37f"/>` +
      `<rect x="70" y="380" width="300" height="90" rx="8" fill="#ffffff"/><rect x="70" y="360" width="300" height="30" rx="8" fill="#e9eef2"/>` +
      `<rect x="400" y="380" width="300" height="90" rx="8" fill="#ffffff"/><rect x="400" y="360" width="300" height="30" rx="8" fill="#e9eef2"/>` +
      `<rect x="330" y="300" width="140" height="60" fill="#8b6a45"/>`,
  )
}

function museum(): string {
  const defs =
    '<linearGradient id="h" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#efeae2"/><stop offset="1" stop-color="#d8d0c2"/></linearGradient>'
  let frames = ''
  const colors = ['#5b7c99', '#a2674a', '#6e8a5c', '#8a6f9e']
  colors.forEach((c, i) => {
    const x = 70 + i * 175
    frames += `<rect x="${x}" y="150" width="130" height="170" fill="#4a3b2a"/><rect x="${x + 10}" y="160" width="110" height="150" fill="${c}"/>`
  })
  return placeSvgText(
    defs,
    `<rect width="${PW}" height="${PH}" fill="url(#h)"/>${frames}` +
      `<rect y="440" width="${PW}" height="160" fill="#b8a98f"/>` +
      `<rect x="300" y="380" width="200" height="40" fill="#6b5a45"/><rect x="320" y="420" width="10" height="40" fill="#6b5a45"/><rect x="470" y="420" width="10" height="40" fill="#6b5a45"/>`,
  )
}

const drawPlace: Record<PlacePictureKind, () => string> = { inn, room, museum }

export function placeSvg(kind: PlacePictureKind): Uint8Array {
  return new TextEncoder().encode(drawPlace[kind]())
}
