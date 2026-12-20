import { describe, expect, it } from 'vitest'
import { DATA_PATTERNS } from './prefetch'
import { DATA } from './prefetchData'

describe('prefetch', () => {
  it('lists every route its data chunk can warm, so a press reaches them', () => {
    expect([...DATA_PATTERNS].sort()).toEqual(Object.keys(DATA).sort())
  })
})
