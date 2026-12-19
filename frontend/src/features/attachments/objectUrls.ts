/**
 * One object URL per Blob, shared by every component showing it, revoked once
 * the last one lets go. The revoke waits a tick so a StrictMode remount, or a
 * thumbnail moving between lists, keeps its picture.
 */
const entries = new WeakMap<Blob, { url: string; users: number; timer: ReturnType<typeof setTimeout> | null }>()

function entryFor(blob: Blob) {
  let e = entries.get(blob)
  if (!e) {
    e = { url: URL.createObjectURL(blob), users: 0, timer: null }
    entries.set(blob, e)
  }
  return e
}

export function objectUrlFor(blob: Blob): string {
  return entryFor(blob).url
}

export function holdObjectUrl(blob: Blob): () => void {
  const e = entryFor(blob)
  e.users += 1
  if (e.timer) clearTimeout(e.timer)
  e.timer = null
  return () => {
    e.users -= 1
    if (e.users > 0) return
    e.timer = setTimeout(() => {
      if (e.users > 0) return
      URL.revokeObjectURL(e.url)
      entries.delete(blob)
    }, 0)
  }
}
