import type { Actor, ChangeOp, ChangeSet, ItemTime, Member, Money } from '@/api/types'
import { copy } from '@/copy'
import { formatMoney, type MoneyBook } from '@/lib/money'
import { formatItemTime, formatMonthDay } from '@/lib/time'

const t = copy.activity

/** Who is who, and the book's currencies: what it takes to put a change in words. */
export interface People {
  me: string
  members: Member[]
  book: MoneyBook
}

function nameOf(id: string | null | undefined, { me, members }: People): string | null {
  if (!id) return null
  if (id === me) return t.who.you
  return members.find((m) => m.id === id)?.name ?? null
}

export const isAi = (cs: ChangeSet): boolean => cs.actor.via === 'mcp'

/** "你", "小禾", "小禾的 AI（Claude）", "你的 AI" — an AI is never a new member (product design §9.4). */
export function actorLabel(actor: Actor, people: People): string {
  const name = nameOf(actor.member_id, people) ?? t.who.unknown
  if (actor.via !== 'mcp') return name
  const mine = actor.member_id === people.me
  if (actor.client_name) return mine ? t.who.yourAiNamed(actor.client_name) : t.who.aiNamed(name, actor.client_name)
  return mine ? t.who.yourAi : t.who.ai(name)
}

/** The bare name of the person behind a change set, for "等小禾本人确认". */
export function ownerName(cs: ChangeSet, people: People): string {
  return nameOf(cs.actor.member_id, people) ?? t.who.unknown
}

export function entityWord(entity: string): string {
  return t.entity[entity] ?? t.entity.other ?? ''
}

/**
 * `ChangeOp.title` is the entity's own title, or null (contract v0.2) for things
 * without one. A day has no id and is named by its `date`.
 */
type OpLike = { entity: string; title: string | null; date?: string | null }

const dayDate = (op: OpLike): string | null => (op.entity === 'day' && op.date ? formatMonthDay(op.date) : null)
/** A 手记 has no title either; its operation carries its `date` too. */
const journalDate = (op: OpLike): string | null => (op.entity === 'journal' && op.date ? formatMonthDay(op.date) : null)

export function opTitle(op: OpLike): string {
  const date = dayDate(op)
  if (date) return t.dayTitle(date)
  const journal = journalDate(op)
  if (journal) return t.journalTitle(journal)
  return op.title || t.untitled(entityWord(op.entity))
}

/** Only an AI's own sentence (describe_change) is shown as is; any other summary is ignored. */
export function aiSummary(cs: ChangeSet): string | null {
  return isAi(cs) && cs.summary ? cs.summary : null
}

const MAX_FIELDS = 3

/** "改了日程「竹林步道」的时间", "加了一条路段", "删了预订「办电话卡」". */
export function phraseOp(op: OpLike & Pick<ChangeOp, 'action' | 'fields'>): string {
  const verb = t.phrase.verb[op.action]
  const labels = [...new Set(op.fields.filter((f) => f.name !== 'sort').map((f) => fieldLabel(f.name)))]
  const list =
    op.action === 'update' && labels.length > 0 ? labels.slice(0, MAX_FIELDS).join(t.phrase.fieldSeparator) : null
  const date = dayDate(op)
  if (date) return t.phrase.day(verb, date, list)
  const entity = entityWord(op.entity)
  const journal = journalDate(op)
  if (journal) return t.phrase.journal(verb, journal)
  const head = op.title ? t.phrase.named(verb, entity, op.title) : t.phrase.unnamed(verb, entity)
  return list ? head + t.phrase.fields(list) : head
}

/**
 * A change set without an AI sentence, phrased from its operations. `total`
 * is the set's `op_count` when `ops` is only the first few (the list's cap).
 */
export function phraseOps(ops: ChangeOp[], total: number = ops.length): string {
  const [first] = ops
  if (total === 1 && first) return phraseOp(first)
  const titled = [
    ...new Set(
      ops.map((o) => (dayDate(o) || journalDate(o) ? opTitle(o) : o.title)).filter((x): x is string => Boolean(x)),
    ),
  ]
  const list = titled.slice(0, 2).map(t.phrase.quoted).join(t.phrase.listSeparator)
  return t.phrase.many(total, list, total > Math.min(titled.length, 2))
}

export function fieldLabel(name: string): string {
  return t.fields[name] ?? t.otherField
}

const MEMBER_FIELDS = new Set(['assignee_member_id', 'member_id', 'from_member_id', 'to_member_id'])

const isMoney = (v: object): v is Money => 'amount' in v && 'currency' in v
const isItemTime = (v: object): v is ItemTime => 'kind' in v

function formatTime(time: ItemTime): string {
  if (time.kind === 'none') return t.value.noTime
  const { primary, secondary } = formatItemTime(time)
  return secondary ? t.value.range(primary, secondary) : primary
}

function formatObject(v: object, book: MoneyBook): string {
  if (Array.isArray(v)) return t.value.items(v.length)
  if (isMoney(v) && typeof v.amount === 'number') return formatMoney(v, book)
  if (isItemTime(v)) return formatTime(v)
  if ('name' in v && typeof v.name === 'string') return v.name
  return t.value.changed
}

/** One side of "字段：旧 → 新", in words. Never raw JSON. */
export function formatValue(field: string, value: unknown, people: People): string {
  if (value === null || value === undefined || value === '') return t.value.empty
  if (MEMBER_FIELDS.has(field) && typeof value === 'string') return nameOf(value, people) ?? t.who.unknown
  if (field === 'status' && typeof value === 'string') return t.value.bookingStatus[value] ?? value
  if (field === 'minutes' && typeof value === 'number') return t.value.minutes(value)
  if (typeof value === 'boolean') return value ? t.value.yes : t.value.no
  if (typeof value === 'string') return /^\d{4}-\d{2}-\d{2}$/.test(value) ? formatMonthDay(value) : value
  if (typeof value === 'number') return String(value)
  if (typeof value === 'object') return formatObject(value, people.book)
  return t.value.changed
}

/** Changing the opaque sort key is not worth a line of its own. */
export function visibleFields(op: ChangeOp): ChangeOp['fields'] {
  return op.fields.filter((f) => f.name !== 'sort')
}

export const canUndo = (cs: ChangeSet): boolean => cs.status === 'applied' || cs.status === 'partially_reverted'
