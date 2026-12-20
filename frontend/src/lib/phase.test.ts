import { describe, expect, it } from 'vitest'
import { phaseOn } from './phase'

const book = { start_date: '2030-03-04', end_date: '2030-03-08' }

describe('phaseOn', () => {
  it.each([
    ['2030-03-03', 'before'],
    ['2030-03-04', 'during'],
    ['2030-03-08', 'during'],
    ['2030-03-09', 'after'],
  ])('%s is %s', (today, phase) => {
    expect(phaseOn(book, today)).toBe(phase)
  })
})
