import { useState } from 'react'
import { albumZipUrl, checkAlbumZip, createAlbumDownload } from '@/api/album'
import type { AlbumFilter } from '@/api/album.types'
import { useUndoToast } from '@/components/ui'
import { album } from '@/copy/album'
import { errorText } from '@/lib/errors'

/** Up to 10000 photos in one ticket (openapi AlbumSelection). */
export const MAX_SELECTION = 10000

/**
 * The browser downloads the ZIP itself (it may be many GB, streamed by the
 * server): a link with `download` is clicked, in this page, so the session
 * cookie goes with it. Before that a HEAD asks whether it would work — it
 * does not use up a ticket — so a refusal is said in words rather than shown
 * as a JSON page in place of the app.
 */
export function triggerDownload(url: string): void {
  const a = document.createElement('a')
  a.href = url
  a.download = ''
  a.rel = 'noopener'
  document.body.appendChild(a)
  a.click()
  a.remove()
}

export type ZipWhat = { filter: AlbumFilter } | { ids: string[] }

export function useZipDownload(bookId: string) {
  const toast = useUndoToast()
  const [busy, setBusy] = useState<string | null>(null)
  const start = async (tag: string, what: ZipWhat) => {
    if ('ids' in what && what.ids.length > MAX_SELECTION) {
      toast.show({ message: album.select.tooMany })
      return
    }
    setBusy(tag)
    try {
      const url =
        'ids' in what
          ? albumZipUrl(bookId, { selection: (await createAlbumDownload(bookId, what.ids)).selection })
          : albumZipUrl(bookId, { filter: what.filter })
      await checkAlbumZip(url)
      triggerDownload(url)
      toast.show({ message: album.download.started })
    } catch (err) {
      toast.show({ message: errorText(err) })
    } finally {
      setBusy(null)
    }
  }
  return { busy, start }
}
