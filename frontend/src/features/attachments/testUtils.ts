/**
 * Test helpers for uploads. jsdom's XMLHttpRequest goes around MSW, and its
 * File cannot be sent by Node's fetch, so tests swap in a fetch transport that
 * re-wraps the bytes in Node's own FormData. The request still goes through
 * MSW and the real mock handlers.
 */
import { afterEach, beforeEach } from 'vitest'
import { setUploadTransport, type UploadTransport } from '@/api/upload'
import type { Attachment } from '@/api/types'
import { db } from '@/mocks/db'

function readBytes(file: Blob): Promise<ArrayBuffer> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(r.result as ArrayBuffer)
    r.onerror = () => reject(new Error('read failed'))
    r.readAsArrayBuffer(file)
  })
}

const fetchTransport: UploadTransport = async (req, headers) => {
  const NodeFormData = (
    await new Response('', { headers: { 'content-type': 'application/x-www-form-urlencoded' } }).formData()
  ).constructor as typeof FormData
  const NodeBlob = (await new Response('').blob()).constructor as typeof Blob
  const bytes = await readBytes(req.file)
  const form = new NodeFormData()
  for (const p of req.parts) {
    if ('json' in p) form.append(p.name, new NodeBlob([JSON.stringify(p.json)], { type: 'application/json' }))
    else form.append(p.name, p.text)
  }
  form.append('file', new NodeBlob([bytes], { type: req.file.type }), req.file.name)
  req.onProgress?.(bytes.byteLength / 2, bytes.byteLength)
  const res = await fetch(req.url, { method: 'POST', headers, body: form })
  return { status: res.status, body: await res.text(), changeSetId: res.headers.get('X-Change-Set') }
}

/** Call at the top of a describe block that uploads. */
export function useFetchUploads(): void {
  beforeEach(() => setUploadTransport(fetchTransport))
  afterEach(() => setUploadTransport(null))
}

/** A tiny fake PNG; `size` overrides the reported size (for the 20 MB check). */
export function pngFile(name: string, size?: number): File {
  const f = new File([new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10, 1, 2, 3])], name, { type: 'image/png' })
  if (size !== undefined) Object.defineProperty(f, 'size', { value: size })
  return f
}

export function storedAttachment(id: string): Attachment | undefined {
  return db.attachments.find((a) => a.id === id)
}

/** Simulate someone (or my AI) changing an attachment after the page loaded. */
export function touchAttachment(id: string, by: string): Attachment {
  const i = db.attachments.findIndex((a) => a.id === id)
  const old = db.attachments[i]
  if (!old) throw new Error(`no attachment ${id}`)
  const next = { ...old, version: old.version + 1, updated_by_member_id: by }
  db.attachments[i] = next
  return next
}
