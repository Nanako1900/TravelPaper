import { cn } from '@/lib/cn'

/**
 * Text inputs and selects: 44px, strong border, orange border while invalid.
 * On a touch screen the text is 16px: iOS Safari zooms the whole page into
 * any field smaller than that when it takes focus. Date and time inputs lose
 * their native look in styles/index.css so they sit like the others; a
 * select keeps room on the right for its chevron (drawn there too).
 */
export const inputClass =
  'min-h-target w-full min-w-0 rounded-control border border-line-strong bg-surface px-3 text-body text-ink pointer-coarse:text-[16px] aria-[invalid=true]:border-payable [&:is(select)]:pr-9'

/** Multi-line text: same look, at least 88px tall. */
export const textareaClass = cn(inputClass, 'min-h-[88px] py-2.5')
