import { cn } from '@/lib/cn'

/** A small 44px chip around a hidden radio: chosen is filled dark. */
export const chipClass = (on: boolean) =>
  cn(
    'inline-flex min-h-target flex-none cursor-pointer items-center justify-center rounded-control border px-3 text-[14px] font-semibold has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-accent',
    on ? 'border-ink bg-ink text-white' : 'border-line-strong bg-surface text-ink',
  )
