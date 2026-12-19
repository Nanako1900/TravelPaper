import { cn } from '@/lib/cn'

/**
 * One primary button per screen (ui.md §5). Everything else is `secondary`,
 * `accent-outline` or `link`.
 *  - primary:        ink background, white text
 *  - accent:         blue background, white text (the alternative primary)
 *  - secondary:      white with a strong border
 *  - accent-outline: blue text and border — a secondary action that should stand out
 *  - link:           text only, still 44px tall
 */
export type ButtonVariant = 'primary' | 'accent' | 'secondary' | 'accent-outline' | 'link'

export interface ButtonStyleProps {
  variant?: ButtonVariant
  /** 22px radius pill, for header actions. */
  pill?: boolean
  block?: boolean
}

const base =
  'inline-flex min-h-target items-center justify-center gap-1.5 whitespace-nowrap text-[14px] font-semibold no-underline transition-colors disabled:opacity-50'

const variants: Record<ButtonVariant, string> = {
  primary: 'bg-ink px-4 text-white hover:bg-ink-2 hover:text-white',
  accent: 'bg-accent px-4 text-white hover:bg-accent-strong hover:text-white',
  secondary: 'border border-line-strong bg-surface px-3.5 text-ink hover:border-ink-3 hover:text-ink',
  'accent-outline': 'border border-accent bg-surface px-3.5 text-accent hover:bg-accent-soft',
  link: 'px-0 text-accent hover:text-accent-strong justify-start',
}

export function buttonClass({ variant = 'secondary', pill = false, block = false }: ButtonStyleProps = {}): string {
  return cn(base, variants[variant], pill ? 'rounded-pill' : 'rounded-control', block && 'w-full')
}
