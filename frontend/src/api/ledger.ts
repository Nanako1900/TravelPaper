import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import { isApiError } from './errors'
import { keys } from './keys'
import { forgetReceiptKey, newReceiptKey, pendingReceiptKey } from './receiptKeys'
import type {
  BalanceSummary,
  Budget,
  Me,
  Money,
  Rate,
  RateTable,
  Settlement,
  TaxRefundOverview,
  Transfer,
} from './types'

const enc = encodeURIComponent
const book = (bookId: string) => `/books/${enc(bookId)}`

/** GET /books/{id}/balances */
export const balancesQuery = (bookId: string) =>
  queryOptions({
    queryKey: keys.balances(bookId),
    queryFn: ({ signal }) => getJson<BalanceSummary>(`${book(bookId)}/balances`, { signal }),
  })

export function useBalances(bookId: string) {
  return useQuery(balancesQuery(bookId))
}

/** GET /books/{id}/settlement */
export const settlementQuery = (bookId: string) =>
  queryOptions({
    queryKey: keys.settlement(bookId),
    queryFn: ({ signal }) => getJson<Settlement>(`${book(bookId)}/settlement`, { signal }),
  })

export function useSettlement(bookId: string) {
  return useQuery(settlementQuery(bookId))
}

/** GET /books/{id}/rates */
export const ratesQuery = (bookId: string) =>
  queryOptions({
    queryKey: keys.rates(bookId),
    queryFn: ({ signal }) => getJson<RateTable>(`${book(bookId)}/rates`, { signal }),
  })

export function useRates(bookId: string) {
  return useQuery(ratesQuery(bookId))
}

/** GET /books/{id}/budget */
export const budgetQuery = (bookId: string) =>
  queryOptions({
    queryKey: keys.budget(bookId),
    queryFn: ({ signal }) => getJson<Budget>(`${book(bookId)}/budget`, { signal }),
  })

export function useBudget(bookId: string) {
  return useQuery(budgetQuery(bookId))
}

/** GET /books/{id}/tax-refunds */
export const taxRefundsQuery = (bookId: string) =>
  queryOptions({
    queryKey: keys.taxRefunds(bookId),
    queryFn: ({ signal }) => getJson<TaxRefundOverview>(`${book(bookId)}/tax-refunds`, { signal }),
  })

export function useTaxRefunds(bookId: string) {
  return useQuery(taxRefundsQuery(bookId))
}

export type TransferWrite =
  /** 标为已转: the payer, or anyone on behalf of a payer nobody has claimed (`onBehalfOf`, for the wording only). */
  | { kind: 'mark'; from_member_id: string; to_member_id: string; amount: Money; onBehalfOf?: string | null }
  /**
   * 已收到: the recipient records a payment nobody marked. When the payer has marked that amount
   * meanwhile, the server confirms that one instead. Retries send the same Idempotency-Key.
   */
  | { kind: 'receive'; from_member_id: string; to_member_id: string; amount: Money }
  /** 确认收到: the recipient, or anyone for a recipient with no account or gone (`onBehalfOf`, for the wording). */
  | { kind: 'confirm'; transfer: Transfer; onBehalfOf?: string | null }
  /**
   * Take back a 已转 nobody has confirmed (the payer, whoever marked it, anyone once the payer is gone),
   * or a one-step confirmation (only whoever marked it; `receipt` when I recorded it as received, for the wording).
   */
  | { kind: 'cancel'; transfer: Transfer; onBehalfOf?: string | null; receipt?: boolean }

export interface TransferWriteResult {
  transfer: Transfer | null
  changeSetId: string | null
  /** 已收到 only: a new record (which I can take back), not a confirmation of the payer's 已转 (final). */
  created?: boolean
}

type Receipt = Extract<TransferWrite, { kind: 'receive' }>

/**
 * 已收到, with the key of the try before when there was one. The server answers a key it knows with what it said
 * then, even when that record was taken back since (in 动态, on another device): then this is a new payment.
 */
async function recordReceived(bookId: string, w: Receipt, owner: string): Promise<TransferWriteResult> {
  const { from_member_id, to_member_id, amount } = w
  const body = { from_member_id, to_member_id, amount }
  const send = (idempotencyKey: string) =>
    request<Transfer>(`${book(bookId)}/transfers/received`, { method: 'POST', body, idempotencyKey })
  const before = pendingReceiptKey(owner, bookId, body)
  let res = await send(before ?? newReceiptKey(owner, bookId, body))
  if (before) {
    const { transfers } = await getJson<Settlement>(`${book(bookId)}/settlement`)
    if (!transfers.some((x) => x.id === res.data.id)) res = await send(newReceiptKey(owner, bookId, body))
  }
  forgetReceiptKey(owner, bookId, body)
  return { transfer: res.data, changeSetId: res.changeSetId, created: res.status === 201 }
}

/** `owner`: who is logged in, whose retries of 已收到 these are. */
export async function writeTransfer(bookId: string, w: TransferWrite, owner = ''): Promise<TransferWriteResult> {
  const base = `${book(bookId)}/transfers`
  if (w.kind === 'mark') {
    const { from_member_id, to_member_id, amount } = w
    const res = await request<Transfer>(base, { method: 'POST', body: { from_member_id, to_member_id, amount } })
    return { transfer: res.data, changeSetId: res.changeSetId }
  }
  if (w.kind === 'receive') return recordReceived(bookId, w, owner)
  const id = enc(w.transfer.id ?? '')
  const ifMatch = w.transfer.version ?? undefined
  if (w.kind === 'confirm') {
    const res = await request<Transfer>(`${base}/${id}/confirm`, { method: 'POST', ifMatch, body: {} })
    return { transfer: res.data, changeSetId: res.changeSetId }
  }
  const res = await request<null>(`${base}/${id}`, { method: 'DELETE', ifMatch })
  forgetReceiptKey(owner, bookId, w.transfer)
  return { transfer: null, changeSetId: res.changeSetId }
}

export function useTransferWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (w: TransferWrite) => writeTransfer(bookId, w, qc.getQueryData<Me | null>(keys.me)?.id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: keys.attention })
      return qc.invalidateQueries({ queryKey: keys.ledger(bookId) })
    },
    onError: (err, w) => {
      // Refused because the ledger moved on since the page read it: show it as it is now.
      if ((w.kind === 'mark' || w.kind === 'receive') && isApiError(err) && err.status === 422)
        void qc.invalidateQueries({ queryKey: keys.ledger(bookId) })
    },
  })
}

export interface RateWrite {
  currency: string
  rate: string
  /** The rate the person saw; null when there was none yet (no If-Match then). */
  current: Rate | null
}

/** PUT /books/{id}/rates/{currency} — the whole book is recalculated, so the whole ledger is refetched. */
export function useRateWrite(bookId: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ currency, rate, current }: RateWrite) => {
      const res = await request<Rate>(`${book(bookId)}/rates/${enc(currency)}`, {
        method: 'PUT',
        body: { rate },
        ifMatch: current?.version,
      })
      return { rate: res.data, changeSetId: res.changeSetId }
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.ledger(bookId) }),
  })
}
