import type { ReactNode } from 'react'

/** A full-width note at the top of a page, e.g. "这本书已归档" or "你在看 12/18 的定稿". */
export function Banner({ children }: { children: ReactNode }) {
  return (
    <div role="note" className="border-b border-line bg-attention-faint px-page py-2.5 text-secondary text-attention">
      {children}
    </div>
  )
}
