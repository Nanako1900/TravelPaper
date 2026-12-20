import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState, useSyncExternalStore } from 'react'
import { startOutbox } from '@/features/outbox/runtime'
import { startVouchers } from '@/features/vouchers/runtime'
import { isStandalone } from '@/lib/standalone'
import { registerShell, removeShell, type ShellUpdates } from '../sw/register'
import { UpdateBar } from './UpdateBar'

const noUpdates: ShellUpdates = {
  ready: () => false,
  subscribe: () => () => undefined,
  apply: () => undefined,
  stop: () => undefined,
}

/** The service worker runs in builds only: under `vite dev` it would fight HMR and MSW's own worker. */
function useShellUpdates(): ShellUpdates {
  const [updates] = useState<ShellUpdates>(() => {
    if (typeof navigator === 'undefined' || !('serviceWorker' in navigator)) return noUpdates
    if (!import.meta.env.PROD) {
      // A worker left by an earlier `npm run preview` on the same address would serve an old build.
      void removeShell().catch(() => undefined)
      return noUpdates
    }
    return registerShell()
  })
  useEffect(() => () => updates.stop(), [updates])
  return updates
}

/**
 * Everything that makes the app work without a network (README "Offline"),
 * started once after the first screen, in its own chunk: the service worker
 * and 「有新版本 · 刷新」, the outbox of 记一笔, the vouchers kept on the phone.
 */
export function OfflineShell() {
  const client = useQueryClient()
  const updates = useShellUpdates()
  const ready = useSyncExternalStore(updates.subscribe, updates.ready, updates.ready)
  useEffect(() => {
    // Ask WebKit not to evict the outbox and the vouchers; it grants this to home-screen apps (README "Offline").
    // Only there: Firefox would show a permission prompt in a browser tab.
    if (isStandalone()) void navigator.storage?.persist?.().catch(() => false)
    const stopOutbox = startOutbox(client)
    const stopVouchers = startVouchers(client)
    return () => {
      stopOutbox()
      stopVouchers()
    }
  }, [client])
  return ready ? <UpdateBar onReload={updates.apply} /> : null
}
