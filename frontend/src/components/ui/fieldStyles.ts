import { cn } from '@/lib/cn'

/** Text inputs and selects: 44px, strong border, orange border while invalid. */
export const inputClass =
  'min-h-target w-full min-w-0 rounded-control border border-line-strong bg-surface px-3 text-body text-ink aria-[invalid=true]:border-payable'

/** Multi-line text: same look, at least 88px tall. */
export const textareaClass = cn(inputClass, 'min-h-[88px] py-2.5')
