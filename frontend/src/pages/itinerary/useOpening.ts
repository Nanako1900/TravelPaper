import { useCallback, useEffect, useRef, useState } from 'react'
import { useLocation } from 'react-router'

/**
 * The editor is open while the address says so, and each time it is opened is
 * a navigation of its own. The router draws a navigation a little later than
 * the cache draws what was saved: until then the old form would still be there,
 * and opening it again in that moment would go on with it. `finish` ends this
 * opening at once, in the same render as the saved item.
 */
export function useOpening() {
  const { key } = useLocation()
  const [finished, setFinished] = useState<string | null>(null)
  const latest = useRef(key)
  useEffect(() => {
    latest.current = key
  }, [key])
  /** Of the navigation on screen now, not of the one the save was sent from. */
  const finish = useCallback(() => setFinished(latest.current), [])
  return {
    isFinished: finished === key,
    finish,
    /** Goes into the form's `key`, so an opening after `finish` always starts from a new form. */
    formKey: finished ?? '',
  }
}
