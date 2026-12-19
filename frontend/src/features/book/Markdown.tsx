import { createElement, useMemo, type ReactNode } from 'react'
import { cn } from '@/lib/cn'
import { parseMarkdown, type Block, type Inline } from './markdownParse'

/**
 * Renders a page body or a journal entry. Every piece of user text becomes a
 * React text node — never HTML (no dangerouslySetInnerHTML anywhere) — and
 * only http(s) links survive parsing (markdown.ts).
 */
function inlines(xs: Inline[], key = ''): ReactNode[] {
  return xs.map((x, i) => {
    const k = `${key}${i}`
    switch (x.kind) {
      case 'text':
        return x.text
      case 'break':
        return <br key={k} />
      case 'strong':
        return (
          <strong key={k} className="font-semibold">
            {inlines(x.children, `${k}.`)}
          </strong>
        )
      case 'link':
        return (
          <a key={k} href={x.href} target="_blank" rel="noopener noreferrer nofollow ugc" className="break-all">
            {inlines(x.children, `${k}.`)}
          </a>
        )
    }
  })
}

const HEADING_CLASS = [
  'font-serif text-[19px] leading-7 font-bold',
  'font-serif text-[17px] leading-6 font-bold',
  'text-[15px] font-bold',
]

function BlockView({ block, headingLevel }: { block: Block; headingLevel: number }) {
  switch (block.kind) {
    case 'heading': {
      const tag = `h${Math.min(headingLevel + block.level - 1, 6)}`
      return createElement(tag, { className: cn('m-0 mt-2', HEADING_CLASS[block.level - 1]) }, inlines(block.content))
    }
    case 'paragraph':
      return <p className="m-0">{inlines(block.content)}</p>
    case 'quote':
      return (
        <blockquote className="m-0 border-l-2 border-line-strong pl-3 text-ink-2">{inlines(block.content)}</blockquote>
      )
    case 'list': {
      const Tag = block.ordered ? 'ol' : 'ul'
      return (
        <Tag
          start={block.ordered && block.start !== 1 ? block.start : undefined}
          className={cn('m-0 flex flex-col gap-1 pl-6', block.ordered ? 'list-decimal' : 'list-disc')}
        >
          {block.items.map((item, i) => (
            <li key={i}>{inlines(item)}</li>
          ))}
        </Tag>
      )
    }
    case 'table':
      return (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-[14px] leading-6">
            <thead>
              <tr>
                {block.head.map((c, i) => (
                  <th key={i} scope="col" className="border-b border-line-strong px-2 py-1 text-left font-semibold">
                    {inlines(c)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {block.rows.map((row, r) => (
                <tr key={r}>
                  {row.map((c, i) => (
                    <td key={i} className="border-b border-divider px-2 py-1 align-top">
                      {inlines(c)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )
  }
}

interface MarkdownProps {
  source: string
  /** The HTML level a `#` heading becomes (default 3: inside a page that has an h2 title). */
  headingLevel?: number
  className?: string
}

export function Markdown({ source, headingLevel = 3, className }: MarkdownProps) {
  const blocks = useMemo(() => parseMarkdown(source), [source])
  return (
    <div className={cn('flex flex-col gap-3 break-words', className)}>
      {blocks.map((b, i) => (
        <BlockView key={i} block={b} headingLevel={headingLevel} />
      ))}
    </div>
  )
}
