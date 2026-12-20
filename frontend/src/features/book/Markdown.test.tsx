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
})
