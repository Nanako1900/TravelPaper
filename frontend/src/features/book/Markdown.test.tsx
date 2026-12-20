import { screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'vitest'
import { renderWithProviders } from '@/test/render'
import { Markdown } from './Markdown'

type Flagged = Window & { __pwned?: number }

describe('<Markdown>', () => {
  afterEach(() => {
    delete (window as Flagged).__pwned
  })

  it('shows a script tag and an onerror attribute as text, and runs neither', () => {
    const body = '<script>window.__pwned = 1</script>\n<img src="x" onerror="window.__pwned = 2">'
    const { container } = renderWithProviders(<Markdown source={body} />)
    expect(screen.getByText(/<script>window.__pwned = 1<\/script>/)).toBeInTheDocument()
    expect(screen.getByText(/onerror="window.__pwned = 2"/)).toBeInTheDocument()
    expect(container.querySelector('script')).toBeNull()
    expect(container.querySelector('img')).toBeNull()
    expect(container.querySelector('[onerror]')).toBeNull()
    expect((window as Flagged).__pwned).toBeUndefined()
  })

  it('renders headings, bold, lists, tables and safe links', () => {
    renderWithProviders(
      <Markdown
        source={'# 题\n\n**粗**和[链接](https://example.com/x)\n\n- 甲\n\n| a | b |\n|---|---|\n| 1 | 2 |'}
        headingLevel={2}
      />,
    )
    expect(screen.getByRole('heading', { level: 2, name: '题' })).toBeInTheDocument()
    expect(screen.getByText('粗').tagName).toBe('STRONG')
    const link = screen.getByRole('link', { name: '链接' })
    expect(link).toHaveAttribute('href', 'https://example.com/x')
    expect(link).toHaveAttribute('rel', expect.stringContaining('noopener'))
    expect(screen.getByRole('listitem')).toHaveTextContent('甲')
    expect(screen.getByRole('columnheader', { name: 'a' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: '2' })).toBeInTheDocument()
  })

  it('never links a javascript: address', () => {
    renderWithProviders(<Markdown source="[点我](javascript:alert(1))" />)
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
    expect(screen.getByText(/点我/)).toBeInTheDocument()
  })

  it('does not repeat the page title when the body opens with it', () => {
    renderWithProviders(<Markdown source={'# 带什么\n\n## 证件\n\n- 护照'} title="带什么" headingLevel={3} />)
    expect(screen.queryByRole('heading', { name: '带什么' })).not.toBeInTheDocument()
    expect(screen.getByRole('heading', { name: '证件' })).toBeInTheDocument()
  })

  it('gives each column of a wide table a readable floor and pins its first column', () => {
    const head = '| 天 | 城市 | 上午 | 午饭 | 下午 | 晚饭 |'
    const rule = '|---|---|---|---|---|---|'
    const row = '| 第 1 天 | 雾川 | 坐车过来 | 车上吃便当 | 老街散步 | 河边食堂 |'
    renderWithProviders(<Markdown source={[head, rule, row].join('\n')} />)
    const first = screen.getByRole('cell', { name: '第 1 天' })
    expect(first).toHaveClass('sticky')
    expect((first.firstElementChild as HTMLElement).style.minWidth).toBe('4em')
    expect((screen.getByRole('cell', { name: '车上吃便当' }).firstElementChild as HTMLElement).style.minWidth).toBe(
      '5em',
    )
  })
})
