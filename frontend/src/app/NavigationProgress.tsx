import { useEffect, useState } from 'react'
import { useNavigation } from 'react-router'
import { copy } from '@/copy'

/** A switch that is ready within this never shows the line. */
const SHOW_AFTER_MS = 150

/**
 * While the next page's code is on the way the current page stays on screen;
 * after a moment a thin line at the very top says something is happening.
 */
export function NavigationProgress() {
  const loading = useNavigation().state === 'loading'
  const [shown, setShown] = useState(false)
  useEffect(() => {
    const id = window.setTimeout(() => setShown(loading), loading ? SHOW_AFTER_MS : 0)
    return () => window.clearTimeout(id)
  }, [loading])
  if (!shown) return null
  return (
    <div
      role="progressbar"
      aria-label={copy.ui.navigating}
      className="pointer-events-none fixed inset-x-0 top-0 z-50 h-[3px] overflow-hidden print:hidden"
    >
      <div className="tp-progress h-full w-1/3 bg-accent" />
    </div>
  )
}
