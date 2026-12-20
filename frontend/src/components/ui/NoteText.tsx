import { copy } from '@/copy'
import { cn } from '@/lib/cn'
import { useNoteFold } from './noteFold'

/** The note's text with its line breaks kept; folded to four lines while `folded`. */
export function NoteBody({ text, folded, className }: { text: string; folded: boolean; className?: string }) {
  // Folded, blank lines between paragraphs would spend the four lines on nothing.
  const shown = folded ? text.replace(/\n\s*\n+/g, '\n') : text
  return (
    <span className={cn('whitespace-pre-line break-words', folded ? 'line-clamp-4' : 'block', className)}>{shown}</span>
  )
}

export function NoteToggle({ open, onToggle, className }: { open: boolean; onToggle: () => void; className?: string }) {
  return (
    <button
      type="button"
      aria-expanded={open}
      onClick={onToggle}
      className={cn('min-h-9 self-start bg-transparent px-0 text-label font-semibold text-accent', className)}
    >
      {open ? copy.ui.note.less : copy.ui.note.more}
    </button>
  )
}

/**
 * A free-text note (an item's, a leg's, a booking's): line breaks kept,
 * a long one folded to four lines with "展开全文".
 */
export function NoteText({ text, className }: { text: string; className?: string }) {
  const fold = useNoteFold(text)
  return (
    <span className="flex flex-col">
      <NoteBody text={text} folded={fold.long && !fold.open} className={className} />
      {fold.long && <NoteToggle open={fold.open} onToggle={fold.toggle} />}
    </span>
  )
}
