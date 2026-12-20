// Differential test against the checked-in engine, with no mock API or network.
import { register } from 'node:module'
register('./imports.mjs', import.meta.url)
const engine = await import('@/features/ledger/engine/index')
const { buildSampleLedger } = await import('@/mocks/fixtures/sampleLedger')
const { SAMPLE } = await import('@/mocks/fixtures/sampleTrip')

const money = (amount, currency = 'CNY') => ({ amount, currency })
let state = 20261219
function pick(n) {
  state = (Math.imul(state, 1664525) + 1013904223) >>> 0
  return state % n
}

function example(input) {
  const rates = new Map(Object.entries(input.rates))
  // B6 counts the known card charge even when a received refund has no
  // rate. Older frontend engines drop both. Omit only that unpriced refund
  // from their calculation and send the original, complete input to Go.
  const expenses = input.expenses.map(e => {
    const refund = e.tax_refund?.status === 'refunded' && e.tax_refund.refunded
    if (e.charged?.currency === input.settle && refund && refund.currency !== input.settle &&
        !rates.has(refund.currency) && engine.effectiveOf(e, input.settle, rates) === null) {
      return { ...e, tax_refund: null }
    }
    return e
  })
  const balances = engine.memberBalances({ ...input, expenses, rates })
  const nets = balances.map((b, i) => ({ ...b, order: input.members[i].order }))
  const active = input.members.filter(m => m.status === 'active').map(m => m.id)
  const detail = expenses.map(e => {
    const effective = engine.effectiveOf(e, input.settle, rates)
    const amount = effective?.amount ?? 0
    return {
      effective,
      pending: engine.pendingRefundOf(e, input.settle, rates),
      paid: Object.fromEntries(engine.paidShares(e, amount, input.members)),
      owed: Object.fromEntries(engine.owedShares(e, amount, input.members, active)),
      estimate: engine.estimateRefund(e.amount, '0.08'),
      excluded: engine.taxExcluded(e.amount, '0.10')
    }
  })
  console.log(JSON.stringify({
    input, balances, detail, suggestions: engine.suggestTransfers(nets),
    payer: engine.suggestedPayer(balances, input.members) ?? ''
  }))
}

const fixture = buildSampleLedger(SAMPLE.bookId, '2026-12-19', new Date('2026-12-19T00:00:00Z'))
example({
  members: Object.values(SAMPLE.members).map((id, order) => ({ id, order, status: 'active' })),
  expenses: fixture.expenses, transfers: fixture.transfers, settle: 'CNY',
  rates: Object.fromEntries(engine.rateMap(fixture.rates))
})

const currencies = ['JPY','CNY','USD','KWD','EUR','AMD','GYD','HUF','MNT','MUR','RSD','TZS','UZS']
const modes = ['equal', 'subset', 'shares', 'exact', 'personal']
const statuses = ['pending_customs','customs_confirmed','refunded','failed']
for (let k = 0; k < 512; k++) {
  const members = Array.from({ length: 2 + pick(11) }, (_, i) =>
    ({ id: String(i), order: i + 1, status: 'active' })).reverse()
  const rates = Object.fromEntries(currencies.filter(c => c !== 'USD').map((c,i) =>
    [c, ['0.0485','7.1234','0.5','1.000000000001'][i % 4]]))
  const settle = ['CNY','JPY','KWD'][k % 3]
  const expenses = Array.from({ length: 9 }, (_, j) => {
    const currency = currencies[pick(currencies.length)]
    const mode = modes[(k + j) % modes.length]
    const n = 100 + pick(900000)
    const parts = members.slice(0, mode === 'personal' ? 1 : 1 + pick(members.length)).map(m => ({ member_id: m.id }))
    if (mode === 'shares') parts.forEach(p => { p.shares = 1 + pick(1000) })
    if (mode === 'exact') parts.forEach((p,i) => { p.amount = i === 0 ? n - parts.length + 1 : 1 })
    const second = mode !== 'personal' && j % 2 === 0 ? 1 + pick(n - 1) : 0
    const payers = [{ member_id: '0', amount: n - second }]
    if (second) payers.push({ member_id: '1', amount: second })
    if (mode === 'personal') parts[0].member_id = '0'
    const status = statuses[(k + j) % statuses.length]
    return {
      amount: money(n,currency), charged: j % 3 === 0 ? money(1 + pick(10000),settle) : null,
      split: { mode, parts: mode === 'equal' && j % 2 === 0 ? [] : parts }, payers,
      tax_refund: j % 4 === 0 ? null : {
        status, estimated_refund: money(77,currency),
        refunded: status === 'refunded' ? money(50,currency) : null
      }
    }
  })
  const transfers = ['sent','confirmed'].map(status =>
    ({ from_member_id:'0', to_member_id:'1', amount:money(1 + pick(1234),settle), status }))
  example({ members, expenses, transfers, settle, rates })
}
