import { notifyManager, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { useBookings, type BookingPatch } from '@/api/bookings'
import type { RequestOptions } from '@/api/client'
import { ApiError } from '@/api/errors'
import type { Booking } from '@/api/types'
import { UndoToastContext, type UndoToastOptions } from '@/components/ui/undoToastContext'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { useBookingRowActions } from './useBookingRowActions'

const { me, he } = SAMPLE.members
const ID = SAMPLE.bookings.sim
const SIM = '办电话卡'
const MINE = '办两张电话卡'

/** One booking on a server that counts versions as the real one does: every write is one on, a delete too. */
class Server {
  now: Booking = { ...(db.bookings.find((b) => b.id === ID) as Booking), assignee_member_id: null, version: 1 }
  deleted = false
  /** Change set → the booking before it, and the version it wrote. */
  sets = new Map<string, { before: Booking; version: number }>()
  theirTitles = 0
  /** How many of my writes were refused. */
  refused = 0
  /** Their titles I was asked about: my title was refused, or joined a refused one, and theirs was shown. */
  asked = new Set<string>()
  wroteMine = false
  overwritten: string[] = []

  private write(patch: Partial<Booking>, by: string, deleted = false) {
    const before = this.now
    this.now = { ...before, ...patch, version: before.version + 1, updated_by_member_id: by }
    this.deleted = deleted
    const id = `cs-${this.now.version}`
    this.sets.set(id, { before, version: this.now.version })
    return id
  }

  theyChange(patch: Partial<Booking>) {
    if (this.deleted) this.write({}, he)
    this.write(patch, he)
  }

  private revert(id: string) {
    const set = this.sets.get(id)
    const done = set?.version === this.now.version
    const changeSetId = done ? this.write({ ...set.before }, me) : null
    return {
      data: { change_set: null, results: [{ op_id: 'op', outcome: done ? 'reverted' : 'skipped', reason: null }] },
      changeSetId,
    }
  }

  request(path: string, { method, body, ifMatch }: RequestOptions) {
    const end = path.split('/').at(-1)
    if (end === 'revert') return this.revert(path.split('/').at(-2) ?? '')
    if (this.deleted) throw new ApiError(404, 'not_found', 'not found')
    if (ifMatch !== this.now.version) {
      this.refused += 1
      throw new ApiError(409, 'version_conflict', 'version conflict', { current: this.now })
    }
    const patch = method === 'PATCH' ? (body as BookingPatch) : {}
    if (patch.title) {
      if (![SIM, MINE, ...this.asked].includes(this.now.title)) this.overwritten.push(this.now.title)
      this.wroteMine = true
    }
    if (end === 'claim') patch.assignee_member_id = me
    if (end === 'mark-booked') patch.status = 'booked'
    const changeSetId = this.write(patch, me, method === 'DELETE')
    return { data: method === 'DELETE' ? null : this.now, changeSetId }
  }
}

const at = vi.hoisted(() => ({ server: null as unknown }))
const server = () => at.server as Server
vi.mock('@/api/client', async (original) => ({
  ...(await original<object>()),
  request: async (path: string, options: RequestOptions) => Promise.resolve(server().request(path, options)),
  getAllPages: async () => Promise.resolve({ items: server().deleted ? [] : [server().now], next_cursor: null }),
}))

const MY_STEPS = ['note', 'mark', 'claim', 'delete', 'undo', 'mine'] as const
const STEPS = [...MY_STEPS, 'they', 'read'] as const
type Step = (typeof STEPS)[number]

/** Everything here is answered in microtasks: there is no network, and no timer to wait for. */
const settle = () =>
  act(async () => {
    for (let i = 0; i < 40; i++) await Promise.resolve()
  })

/** The page's row, with my title refused and waiting on it because they had changed something else. */
async function start() {
  at.server = new Server()
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } })
  const toast: { now: UndoToastOptions | null } = { now: null }
  const api = { show: (t: UndoToastOptions) => void (toast.now = t), dismiss: () => {} }
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <UndoToastContext value={api}>{children}</UndoToastContext>
    </QueryClientProvider>
  )
  const { result, unmount } = renderHook(() => ({ actions: useBookingRowActions('b'), list: useBookings('b') }), {
    wrapper,
  })
  await settle()
  const row = () => result.current.list.data?.items[0]
  const prompt = () => result.current.actions.conflictOn(ID)

  /** Does it, and waits for the answers. false = there is no such button now. */
  const step = async (s: Step): Promise<boolean> => {
    const { actions } = result.current
    const b = row()
    const refused = server().refused
    const todo = b?.status === 'todo'
    const can: Record<Step, unknown> = {
      note: b,
      mark: todo,
      claim: todo && b.assignee_member_id === null,
      delete: b,
      undo: toast.now?.onUndo,
      mine: b && prompt(),
      they: true,
      read: b?.version !== (server().deleted ? undefined : server().now.version),
    }
    if (!can[s]) return false
    act(() => {
      if (s === 'they') server().theyChange({ title: `对方改的第 ${++server().theirTitles} 个标题` })
      else if (s === 'read') void result.current.list.refetch()
      else if (s === 'mine') actions.useMine(ID)
      else if (s === 'undo') {
        const undo = toast.now?.onUndo
        toast.now = null
        undo?.()
      } else if (b) {
        if (s === 'note') actions.run(b, { kind: 'edit', patch: { note: '提前买' } })
        else actions.run(b, { kind: s === 'mark' ? 'mark-booked' : s })
      }
    })
    await settle()
    const shown = prompt()
    if (server().refused > refused && shown?.write.kind === 'edit' && shown.write.patch.title)
      if (shown.theirs.version === server().now.version) server().asked.add(shown.theirs.title)
    return true
  }

  const seen = row()
  server().theyChange({ due_date: '2030-01-01' })
  act(() => result.current.actions.run(seen as Booking, { kind: 'edit', patch: { title: MINE } }))
  await settle()
  return { step, unmount }
}

/** What is wrong after `steps` and then 还是用我的 until nothing waits; null = nothing. undefined = not possible. */
async function wrongAfter(steps: readonly Step[]): Promise<string | null | undefined> {
  const { step, unmount } = await start()
  try {
    for (const s of steps) if (!(await step(s))) return undefined
    await step('read')
    const refused = server().refused
    let choices = 0
    while (choices < 10 && (await step('mine'))) choices += 1
    if (server().overwritten.length > 0) return 'their title was written over unasked'
    if (choices === 10) return 'keeps asking'
    if (!server().wroteMine && !server().deleted) return 'my title was lost'
    if (!steps.includes('they') && server().refused > refused) return 'asked again though nobody else changed it'
    return null
  } finally {
    unmount()
  }
}

describe('my title waits for a choice; then every order of what I and they can do', () => {
  it('never writes over a title of theirs I was not asked about, never loses mine, never asks twice for nothing', async () => {
    notifyManager.setScheduler(queueMicrotask)
    const LENGTH = 4
    const wrong: Record<string, string> = {}
    let ran = 0
    let possible: Step[][] = [[]]
    for (let n = 1; n <= LENGTH; n++) {
      const next: Step[][] = []
      for (const steps of possible.flatMap((p) => STEPS.map((s) => [...p, s]))) {
        const problem = await wrongAfter(steps)
        if (problem === undefined) continue
        ran += 1
        next.push(steps)
        if (problem) wrong[steps.join(' → ')] = problem
      }
      possible = next
    }
    console.log(`orders: ${ran}, wrong: ${Object.keys(wrong).length}`)
    expect(wrong).toEqual({})
    expect(ran).toBeGreaterThan(1000)
  }, 120_000)
})
