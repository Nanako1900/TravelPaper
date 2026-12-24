import { notifyManager, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { useBookings, type BookingPatch, type BookingWrite } from '@/api/bookings'
import type { RequestOptions } from '@/api/client'
import { ApiError } from '@/api/errors'
import type { Booking } from '@/api/types'
import { UndoToastContext, type UndoToastOptions } from '@/components/ui/undoToastContext'
import { db } from '@/mocks/db'
import { SAMPLE } from '@/mocks/fixtures/sampleTrip'
import { useBookingRowActions } from './useBookingRowActions'

const { me, he } = SAMPLE.members
const ID = SAMPLE.bookings.sim
const yen = (amount: number) => ({ amount, currency: 'JPY' })

/** What waits for my choice, and what they change in the same field. */
const CASES = {
  标题: {
    waits: { kind: 'edit', patch: { title: '办两张电话卡' } },
    mine: { title: '办两张电话卡' },
    theirs: (n: number) => ({ title: `对方改的第 ${n} 个标题` }),
  },
  标为已订的金额: {
    waits: { kind: 'mark-booked', body: { paid: yen(200) } },
    mine: { paid: yen(200) },
    theirs: (n: number) => ({ paid: yen(900 + n) }),
  },
} satisfies Record<string, { waits: BookingWrite; mine: BookingPatch; theirs: (n: number) => BookingPatch }>
type Case = (typeof CASES)[keyof typeof CASES]

/** The field at stake in `x`, as text; null when it is not there, or empty. */
const stake = (x: BookingPatch | undefined, { mine }: Case): string | null => {
  const [key] = Object.keys(mine) as (keyof BookingPatch)[]
  return key && x?.[key] ? JSON.stringify(x[key]) : null
}

/** One booking on a server that counts versions as the real one does: every write is one on, a delete too. */
class Server {
  now: Booking = { ...(db.bookings.find((b) => b.id === ID) as Booking), assignee_member_id: null, version: 1 }
  deleted = false
  /** Change set → the booking before it, and the version it wrote. */
  sets = new Map<string, { before: Booking; version: number }>()
  theirChanges = 0
  /** They change it right after my next 撤回. */
  theyFollow = false
  /** How many of my writes were refused. */
  refused = 0
  /** What I may write over: what was there at first, mine, and what I was asked about (see `step`). */
  asked: Set<string | null>
  wroteMine = false
  overwritten: string[] = []

  private at: Case

  constructor(at: Case) {
    this.at = at
    this.asked = new Set([stake(this.now, at), stake(at.mine, at)])
  }

  private write(patch: Partial<Booking>, by: string, deleted = false) {
    const before = this.now
    this.now = { ...before, ...patch, version: before.version + 1, updated_by_member_id: by }
    this.deleted = deleted
    const id = `cs-${this.now.version}`
    this.sets.set(id, { before, version: this.now.version })
    return id
  }

  theyChange(patch: Partial<Booking> = this.at.theirs(++this.theirChanges)) {
    if (this.deleted) this.write({}, he)
    this.write(patch, he)
  }

  private revert(id: string) {
    const set = this.sets.get(id)
    const done = set?.version === this.now.version
    const changeSetId = done ? this.write({ ...set.before }, me) : null
    if (this.theyFollow) this.theyChange()
    this.theyFollow = false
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
    const patch = { ...(body as BookingPatch | undefined) }
    if (stake(patch, this.at)) {
      const before = stake(this.now, this.at)
      if (!this.asked.has(before)) this.overwritten.push(String(before))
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

/** 改备注, 标为已订, 认领, 删除, 撤回, 还是用我的; they change the same field, also
 *  right after my 撤回, before the page has read the list for it; the list is read again. */
const STEPS = ['note', 'mark', 'claim', 'delete', 'undo', 'mine', 'they', 'undo+they', 'read'] as const
type Step = (typeof STEPS)[number]

/** Everything here is answered in microtasks: there is no network, and no timer to wait for. */
const settle = () =>
  act(async () => {
    for (let i = 0; i < 40; i++) await Promise.resolve()
  })

/** The page's row, with my write refused and waiting on it because they had changed something else. */
async function start(c: Case) {
  at.server = new Server(c)
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: Infinity } } })
  const toast: { now: UndoToastOptions | null } = { now: null }
  const api = { show: (t: UndoToastOptions) => void (toast.now = t), dismiss: () => {} }
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <UndoToastContext value={api}>{children}</UndoToastContext>
    </QueryClientProvider>
  )
  const { result, unmount } = renderHook(() => ({ actions: useBookingRowActions('b', me), list: useBookings('b') }), {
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
      'undo+they': toast.now?.onUndo,
      mine: b && prompt(),
      they: true,
      read: b?.version !== (server().deleted ? undefined : server().now.version),
    }
    if (!can[s]) return false
    act(() => {
      if (s === 'they') server().theyChange()
      else if (s === 'read') void result.current.list.refetch()
      else if (s === 'mine') actions.useMine(ID)
      else if (s === 'undo' || s === 'undo+they') {
        server().theyFollow = s === 'undo+they'
        const undo = toast.now?.onUndo
        toast.now = null
        undo?.()
      } else if (b) {
        if (s === 'note') actions.run(b, { kind: 'edit', patch: { note: '提前买' } })
        else actions.run(b, { kind: s === 'mark' ? 'mark-booked' : s })
      }
    })
    await settle()
    // Asked = refused just now, and the question it left is about this field, on top of theirs as it is stored, and says it is theirs.
    const shown = prompt()
    const about =
      shown?.write.kind === 'edit' ? shown.write.patch : shown?.write.kind === 'mark-booked' && shown.write.body
    if (
      server().refused > refused &&
      shown?.theirs.version === server().now.version &&
      shown.by === he &&
      stake(about || undefined, c)
    )
      server().asked.add(stake(shown.theirs, c))
    return true
  }

  const seen = row()
  server().theyChange({ due_date: '2030-01-01' })
  act(() => result.current.actions.run(seen as Booking, c.waits))
  await settle()
  return { step, unmount }
}

/** What is wrong after `steps` and then 还是用我的 until nothing waits; null = nothing. undefined = not possible. */
async function wrongAfter(c: Case, steps: readonly Step[]): Promise<string | null | undefined> {
  const { step, unmount } = await start(c)
  try {
    for (const s of steps) if (!(await step(s))) return undefined
    await step('read')
    const refused = server().refused
    let choices = 0
    while (choices < 10 && (await step('mine'))) choices += 1
    if (server().overwritten.length > 0) return 'theirs was written over unasked'
    if (choices === 10) return 'keeps asking'
    if (!server().wroteMine && !server().deleted) return 'mine was lost'
    if (!steps.some((s) => s.includes('they')) && server().refused > refused)
      return 'asked again though nobody else changed it'
    return null
  } finally {
    unmount()
  }
}

describe('my change waits for a choice; then every order of what I and they can do', () => {
  it.each(Object.entries(CASES))(
    '%s: theirs is never written over unasked, mine is never lost, and nothing is asked twice for nothing',
    async (_, c) => {
      notifyManager.setScheduler(queueMicrotask)
      const wrong: Record<string, string> = {}
      let ran = 0
      let possible: Step[][] = [[]]
      for (let length = 1; length <= 4; length++) {
        const next: Step[][] = []
        for (const steps of possible.flatMap((p) => STEPS.map((s) => [...p, s]))) {
          const problem = await wrongAfter(c, steps)
          if (problem === undefined) continue
          ran += 1
          next.push(steps)
          if (problem) wrong[steps.join(' → ')] = problem
        }
        possible = next
      }
      expect(wrong).toEqual({})
      expect(ran).toBeGreaterThan(2000)
    },
    60_000,
  )
})
