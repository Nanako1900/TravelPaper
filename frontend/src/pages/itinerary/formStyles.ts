import { cn } from '@/lib/cn'

/** Input styles shared by the itinerary and route forms. */
export const inputClass =
  'min-h-target w-full rounded-control border border-line-strong bg-surface px-3 text-body aria-[invalid=true]:border-payable'

export const textareaClass = cn(inputClass, 'py-2.5')
