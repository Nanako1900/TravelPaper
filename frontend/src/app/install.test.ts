import { describe, expect, it } from 'vitest'
import html from '../../index.html?raw'
import manifestText from '../../public/manifest.json?raw'

const manifest = JSON.parse(manifestText) as {
  name: string
  short_name: string
  lang: string
  display: string
  start_url: string
  scope: string
  theme_color: string
  background_color: string
  icons: { src: string; sizes: string; type: string; purpose: string }[]
}

/** Every icon as a data: URL, keyed by its path under public/. */
const icons = Object.fromEntries(
  Object.entries(
    import.meta.glob<string>('../../public/icons/*.png', { query: '?inline', import: 'default', eager: true }),
  ).map(([k, v]) => [k.replace('../../public', ''), v]),
)

/** Width and height from a PNG's header, and whether it has an alpha channel. */
function png(src: string): { w: number; h: number; alpha: boolean } {
  const data = icons[src]
  if (!data) throw new Error(`missing ${src}`)
  const bytes = Uint8Array.from(atob(data.split(',')[1] ?? ''), (c) => c.charCodeAt(0))
  const view = new DataView(bytes.buffer)
  const colorType = bytes[25] ?? 0
  return { w: view.getUint32(16), h: view.getUint32(20), alpha: colorType === 4 || colorType === 6 }
}

describe('added to the home screen', () => {
  it('has a manifest that opens 旅书 full screen at the start', () => {
    expect(manifest).toMatchObject({
      name: '旅书',
      short_name: '旅书',
      lang: 'zh-CN',
      display: 'standalone',
      start_url: '/',
      scope: '/',
    })
    const theme = /<meta name="theme-color" content="([^"]+)"/.exec(html)?.[1]
    expect(manifest.theme_color.toLowerCase()).toBe(theme?.toLowerCase())
    expect(manifest.background_color.toLowerCase()).toBe(theme?.toLowerCase())
  })

  it('has opaque PNG icons of the sizes it names, a maskable one among them', () => {
    expect(manifest.icons.some((i) => i.purpose === 'maskable')).toBe(true)
    for (const icon of manifest.icons) {
      const { w, h, alpha } = png(icon.src)
      expect(`${w}x${h}`).toBe(icon.sizes)
      expect(alpha).toBe(false)
    }
    expect(png('/icons/apple-touch-icon.png')).toEqual({ w: 180, h: 180, alpha: false })
  })

  it('links the manifest and the iOS icon, title and status bar from the page', () => {
    expect(html).toContain('<link rel="manifest" href="/manifest.json" />')
    expect(html).toContain('<link rel="apple-touch-icon" href="/icons/apple-touch-icon.png" />')
    expect(html).toContain('<meta name="apple-mobile-web-app-capable" content="yes" />')
    expect(html).toContain('<meta name="mobile-web-app-capable" content="yes" />')
    expect(html).toContain('<meta name="apple-mobile-web-app-title" content="旅书" />')
    expect(html).toContain('<meta name="apple-mobile-web-app-status-bar-style" content="default" />')
    // Zoom stays allowed.
    expect(html).not.toMatch(/user-scalable=no|maximum-scale=1/)
  })
})
