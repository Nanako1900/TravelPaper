/**
 * Test helpers for album uploads. jsdom's XMLHttpRequest goes around MSW, so
 * the PUTs go through fetch here (with the bytes re-read, as jsdom's Blob
 * cannot be sent by Node's fetch); the real mock handlers still answer. A
 * fresh queue per test.
 */
import { afterEach, beforeEach } from 'vitest'
import { setAlbumPutTransport, type PutTransport } from '@/api/album'
import { setAlbumUploadsForTests } from './albumUploads'

function readBytes(blob: Blob): Promise<ArrayBuffer> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(r.result as ArrayBuffer)
    r.onerror = () => reject(new Error('read failed'))
    r.readAsArrayBuffer(blob)
  })
}

const fetchPut: PutTransport = async (req) => {
  const bytes = new Uint8Array(await readBytes(req.body))
  req.onProgress?.(bytes.length / 2, bytes.length)
  const res = await fetch(req.url, {
    method: 'PUT',
    headers: { ...req.headers, 'Content-Type': req.contentType },
    body: bytes,
  })
  return { status: res.status, body: await res.text(), retryAfter: res.headers.get('Retry-After') }
}

export function useAlbumTestUploads(): void {
  beforeEach(() => {
    setAlbumUploadsForTests(null)
    setAlbumPutTransport(fetchPut)
  })
  afterEach(() => {
    setAlbumPutTransport(null)
    setAlbumUploadsForTests(null)
  })
}

/** A tiny JPEG-looking file (the mock sniffs the first bytes). */
export function jpegFile(name: string, seed = 1): File {
  return new File([new Uint8Array([0xff, 0xd8, 0xff, 0xe0, seed, 2, 3, 4])], name, { type: 'image/jpeg' })
}
