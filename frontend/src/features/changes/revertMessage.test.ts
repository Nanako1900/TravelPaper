import { describe, expect, it } from 'vitest'
import type { RevertOpOutcome } from '@/api/types'
import { revertMessage } from './revertMessage'

const op = (outcome: 'reverted' | 'skipped', reason: 'changed_since' | 'settled' = 'changed_since'): RevertOpOutcome =>
  outcome === 'skipped' ? { op_id: outcome, outcome, reason } : { op_id: outcome, outcome, reason: null }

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

  it('says the money was settled when that is why it was skipped', () => {
    expect(revertMessage({ results: [op('skipped', 'settled')] })).toBe('账已经结清，没能撤回。')
    expect(revertMessage({ results: [op('reverted'), op('skipped', 'settled')] })).toBe(
      '有几处涉及的账已经结清，没有撤回。',
    )
  })
})
