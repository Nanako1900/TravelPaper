import { useEffect, useRef, useState } from 'react'
import { albumOriginalUrl } from '@/api/album'
import type { AlbumPhoto } from '@/api/album.types'
import { ApiError } from '@/api/errors'

export type SaveState =
  | { kind: 'idle' }
  | { kind: 'loading'; pct: number }
  | { kind: 'ready'; file: File }
  | { kind: 'error'; error: unknown }

/** The system share sheet can take files here (iOS Safari 15+, in the home-screen app too). */
export function canShareFiles(): boolean {
  if (typeof navigator === 'undefined' || typeof navigator.canShare !== 'function') return false
  try {
    return navigator.canShare({ files: [new File([new Uint8Array(1)], 'x.jpg', { type: 'image/jpeg' })] })
  } catch {
    return false
  }
}

async function fetchOriginal(url: string, onPct: (pct: number) => void, signal: AbortSignal): Promise<Blob> {
  let res: Response
  try {
    res = await fetch(url, { credentials: 'same-origin', signal })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new ApiError(0, 'network', 'network error')
  }
  if (!res.ok) throw new ApiError(res.status, res.status === 404 ? 'not_found' : 'unknown', `http ${res.status}`)
  const total = Number(res.headers.get('Content-Length')) || 0
  if (!res.body || !total) return res.blob()
  const reader = res.body.getReader()
  const parts: Uint8Array<ArrayBuffer>[] = []
  let got = 0
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    parts.push(value as Uint8Array<ArrayBuffer>)
    got += value.length
    onPct(Math.min(99, Math.floor((got / total) * 100)))
  }
  return new Blob(parts)
}

/**
 * 存到手机: fetch the original (its bytes, untouched), then a second tap hands
 * it to the share sheet, where 存储图像 puts it in Photos. Two taps because
 * the share sheet must open from a tap, and a big original may take longer
 * than the browser keeps one valid. Key the caller by photo id: another
 * photo starts over.
 */
export function useSaveToPhone(bookId: string, photo: AlbumPhoto | null) {
  const [state, setState] = useState<SaveState>({ kind: 'idle' })
  const ctl = useRef<AbortController | null>(null)
  // Leaving the photo (the caller keys this by photo) stops the fetch.
  useEffect(() => () => ctl.current?.abort(), [])

  const fetchIt = async () => {
    if (!photo) return
    const c = new AbortController()
    ctl.current = c
    setState({ kind: 'loading', pct: 0 })
    try {
      const blob = await fetchOriginal(
        albumOriginalUrl(bookId, photo.id),
        (pct) => setState({ kind: 'loading', pct }),
        c.signal,
      )
      const type = photo.mime === 'application/octet-stream' ? '' : photo.mime
      setState({ kind: 'ready', file: new File([blob], photo.filename, { type }) })
    } catch (error) {
      if (error instanceof DOMException && error.name === 'AbortError') return
      setState({ kind: 'error', error })
    }
  }

  const share = async () => {
    if (state.kind !== 'ready') return
    try {
      await navigator.share({ files: [state.file] })
    } catch {
      // Closed without choosing: nothing to say.
    }
  }

  return { state, fetchIt, share }
}
