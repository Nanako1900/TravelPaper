import { describe, expect, it } from 'vitest'
import { revertMessage } from './revertMessage'

const op = (outcome: 'reverted' | 'skipped') => ({
  op_id: outcome,
  outcome,
  reason: outcome === 'skipped' ? ('changed_since' as const) : null,
})

describe('revertMessage', () => {
  it('says 已撤回 when everything was reverted, or there was nothing to report', () => {
    expect(revertMessage({ results: [op('reverted'), op('reverted')] })).toBe('已撤回')
    expect(revertMessage({ results: [] })).toBe('已撤回')
  })

  it('says nothing was undone when every operation was skipped', () => {
    expect(revertMessage({ results: [op('skipped')] })).toBe('这期间有人又改过，没能撤回。')
  })

  it('says some were kept when only part was skipped', () => {
    expect(revertMessage({ results: [op('reverted'), op('skipped')] })).toBe('有几处这期间被人改过，没有撤回。')
  })
})
