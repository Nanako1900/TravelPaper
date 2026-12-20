import { describe, expect, it } from 'vitest'
import { parseInline, parseMarkdown, plainText } from './markdownParse'

describe('parseMarkdown', () => {
  it('reads headings, lists, bold, links and tables', () => {
    const blocks = parseMarkdown(
      ['## 路上', '', '- 一', '- **二**', '', '1. 甲', '2. 乙', '', '| a | b |', '| --- | --- |', '| 1 | 2 |'].join(
        '\n',
      ),
    )
    expect(blocks.map((b) => b.kind)).toEqual(['heading', 'list', 'list', 'table'])
    expect(blocks[0]).toMatchObject({ kind: 'heading', level: 2 })
    expect(blocks[1]).toMatchObject({ kind: 'list', ordered: false })
    expect(blocks[2]).toMatchObject({ kind: 'list', ordered: true, start: 1 })
    expect(blocks[3]).toMatchObject({ kind: 'table', rows: [[[{ text: '1' }], [{ text: '2' }]]] })
  })

  it('joins consecutive lines into one paragraph with line breaks', () => {
    expect(parseMarkdown('一行\n二行')).toEqual([
      {
        kind: 'paragraph',
        content: [{ kind: 'text', text: '一行' }, { kind: 'break' }, { kind: 'text', text: '二行' }],
      },
    ])
  })

  it('keeps only http(s) links; other schemes become plain text', () => {
    expect(parseInline('[好](https://example.com/a)')).toEqual([
      { kind: 'link', href: 'https://example.com/a', children: [{ kind: 'text', text: '好' }] },
    ])
    expect(parseInline('[坏](javascript:alert(1))')).toEqual([
      { kind: 'text', text: '坏' },
      { kind: 'text', text: ')' },
    ])
    expect(parseInline('[数据](data:text/html,x)')).toEqual([{ kind: 'text', text: '数据' }])
  })

  it('treats HTML as text', () => {
    const src = '<script>alert(1)</script> <img src=x onerror="alert(2)">'
    expect(parseMarkdown(src)).toEqual([{ kind: 'paragraph', content: [{ kind: 'text', text: src }] }])
  })

  it('gives a plain-text preview', () => {
    expect(plainText('## 题\n\n- **粗** [链](https://example.com)')).toBe('题 粗 链')
  })
})
