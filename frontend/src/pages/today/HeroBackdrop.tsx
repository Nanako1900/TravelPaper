import type { ReactNode } from 'react'
import './todayHero.css'

/**
 * The cover box behind 今天's top (todayHero.css): a neutral tint until the
 * picture is there, three growing blurs, a scrim under the header and a fade
 * into the ground. Also drawn by the skeleton, so the page does not move.
 */
export function HeroBackdrop({ children }: { children?: ReactNode }) {
  return (
    <div className="tp-hero" data-testid="today-hero">
      {children}
      <div className="tp-hero__blur tp-hero__blur--1" />
      <div className="tp-hero__blur tp-hero__blur--2" />
      <div className="tp-hero__blur tp-hero__blur--3" />
      <div className="tp-hero__scrim" />
      <div className="tp-hero__fade" />
    </div>
  )
}
