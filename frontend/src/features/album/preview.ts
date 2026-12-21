import type { PreparedPreview } from './uploadTypes'

/** openapi uploadAlbumPreview: JPEG, long side ≤ 2048, ≤ 8 MiB, at most 20:1. */
export const PREVIEW_MAX_SIDE = 2048
const PREVIEW_MAX_BYTES = 8 * 1024 * 1024
const DECODE_TIMEOUT_MS = 20_000

/** The browser decodes it, oriented as the photo says (CSS image-orientation: from-image is the default). */
function decode(file: File): Promise<HTMLImageElement | null> {
  return new Promise((resolve) => {
    const url = URL.createObjectURL(file)
    const img = new Image()
    let done = false
    const finish = (ok: boolean) => {
      if (done) return
      done = true
      clearTimeout(timer)
      URL.revokeObjectURL(url)
      resolve(ok && img.naturalWidth > 0 && img.naturalHeight > 0 ? img : null)
    }
    const timer = setTimeout(() => finish(false), DECODE_TIMEOUT_MS)
    img.onload = () => finish(true)
    img.onerror = () => finish(false)
    img.decoding = 'async'
    img.src = url
  })
}

function toJpeg(canvas: HTMLCanvasElement, quality: number): Promise<Blob | null> {
  return new Promise((resolve) => canvas.toBlob((b) => resolve(b), 'image/jpeg', quality))
}

/** The long side ≤ 2048, aspect kept, never upscaled. */
export function previewSize(width: number, height: number): { width: number; height: number } {
  const scale = Math.min(1, PREVIEW_MAX_SIDE / Math.max(width, height))
  return { width: Math.max(1, Math.round(width * scale)), height: Math.max(1, Math.round(height * scale)) }
}

/**
 * A JPEG preview made on this phone, for every photo the browser can decode
 * (api.md: send one before complete, whatever `needs_client_preview` says).
 * iPhone Safari decodes HEIC, which the server may not. RAW and anything else
 * the browser cannot read give null: nothing is sent and the original is
 * untouched either way — this only reads the file.
 */
export async function makePreview(file: File): Promise<PreparedPreview | null> {
  if (typeof document === 'undefined' || typeof URL.createObjectURL !== 'function') return null
  const img = await decode(file)
  if (!img) return null
  const w = img.naturalWidth
  const h = img.naturalHeight
  if (Math.max(w, h) / Math.min(w, h) > 20) return null
  const size = previewSize(w, h)
  const canvas = document.createElement('canvas')
  canvas.width = size.width
  canvas.height = size.height
  try {
    const ctx = canvas.getContext('2d')
    if (!ctx) return null
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(img, 0, 0, size.width, size.height)
    for (const quality of [0.85, 0.7, 0.5]) {
      const blob = await toJpeg(canvas, quality)
      if (blob && blob.size <= PREVIEW_MAX_BYTES) return { blob, width: w, height: h }
    }
    return null
  } finally {
    // iOS keeps canvas memory until the canvas is shrunk.
    canvas.width = 0
    canvas.height = 0
  }
}
