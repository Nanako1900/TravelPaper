import { describe, expect, it } from 'vitest'
import { parseMarkdown, type Block } from './markdownParse'
import { columnMinWidths, textEm } from './tableLayout'

const table = (md: string) => {
  const b = parseMarkdown(md)[0] as Extract<Block, { kind: 'table' }>
  return columnMinWidths(b.head, b.rows)
}

describe('columnMinWidths', () => {
  it('keeps every column of an 8-column table readable, so the table scrolls instead of stacking characters', () => {
    const floors = table(
      [
        '| 天 | 城市 | 上午 | 午饭 | 下午 | 晚饭 | 怎么走 | 预算（每人） |',
        '| --- | --- | --- | --- | --- | --- | --- | --- |',
        '| 第 1 天 | 雾川 | 坐车过来 | 车上吃便当 | 老街散步 | 河边食堂 | 步行为主 | ¥ 3,000 |',
        '| 第 2 天 | 雾川 | 雾川博物馆，先看二楼的临时展 | 早市 | 竹林步道 | 汤屋里的定食 | 公交一日券 | ¥ 4,500 |',
      ].join('\n'),
    )
    expect(floors).toHaveLength(8)
    expect(Math.min(...floors)).toBeGreaterThanOrEqual(3)
    expect(floors[1]).toBe(3) // 雾川: two characters fit on one line
    expect(floors[3]).toBe(5) // 车上吃便当 stays on one line
    expect(floors[2]).toBeGreaterThanOrEqual(7) // the long cell wraps, but not to one character per line
    expect(floors.reduce((a, b) => a + b, 0)).toBeGreaterThan(24) // wider than a phone: it scrolls
  })

  it('fits a table of up to three columns in the phone column, even with long text', () => {
    const floors = table(
      [
        '| 事情 | 谁记着 | 备注 |',
        '| --- | --- | --- |',
        '| 退税单要在出境前拿到海关盖章 | 阿树 | 记得把护照和小票放在一起，别塞进托运行李 |',
      ].join('\n'),
    )
    expect(floors.reduce((a, b) => a + b, 0)).toBeLessThanOrEqual(19)
  })

  it('measures Latin text narrower than Chinese', () => {
    expect(textEm('雾川')).toBe(2)
    expect(textEm('ab')).toBeCloseTo(1.1)
  })
})
