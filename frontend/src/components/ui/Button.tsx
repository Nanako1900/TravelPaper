import type { ButtonHTMLAttributes } from 'react'
import { Link, type LinkProps } from 'react-router'
import { cn } from '@/lib/cn'
import { buttonClass, type ButtonStyleProps } from './buttonStyles'

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> &
  ButtonStyleProps & {
    /**
     * Its request is on the way: disabled (no second tap), `aria-busy`, and
     * three small dots after the label so a slow network does not look like
     * nothing happened.
     */
    busy?: boolean
  }

/** Three dots that pulse in turn; still under 减少动效. */
export function BusyDots() {
  return (
    <span aria-hidden="true" className="inline-flex items-center gap-[3px]">
      {[0, 160, 320].map((d) => (
        <span
          key={d}
          className="size-1 rounded-full bg-current motion-safe:animate-pulse"
          style={{ animationDelay: `${d}ms` }}
        />
      ))}
    </span>
  )
}

export function Button({
  variant,
  pill,
  block,
  className,
  type = 'button',
  busy = false,
  disabled,
  children,
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type}
      className={cn(buttonClass({ variant, pill, block }), busy && 'cursor-progress opacity-80!', className)}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      {...rest}
    >
      {children}
      {busy && <BusyDots />}
    </button>
  )
}

type ButtonLinkProps = LinkProps & ButtonStyleProps

/** A router link that looks like a button. */
export function ButtonLink({ variant, pill, block, className, ...rest }: ButtonLinkProps) {
  return <Link className={cn(buttonClass({ variant, pill, block }), className)} {...rest} />
}
