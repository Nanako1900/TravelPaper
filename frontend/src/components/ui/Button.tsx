import type { ButtonHTMLAttributes } from 'react'
import { Link, type LinkProps } from 'react-router'
import { cn } from '@/lib/cn'
import { buttonClass, type ButtonStyleProps } from './buttonStyles'

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & ButtonStyleProps

export function Button({ variant, pill, block, className, type = 'button', ...rest }: ButtonProps) {
  return <button type={type} className={cn(buttonClass({ variant, pill, block }), className)} {...rest} />
}

type ButtonLinkProps = LinkProps & ButtonStyleProps

/** A router link that looks like a button. */
export function ButtonLink({ variant, pill, block, className, ...rest }: ButtonLinkProps) {
  return <Link className={cn(buttonClass({ variant, pill, block }), className)} {...rest} />
}
