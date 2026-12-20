/**
 * iOS Safari only raises the keyboard for a field focused inside the tap
 * itself. The 记一笔 sheet loads lazily and focuses its amount a moment
 * later, so on a touch screen the tap first focuses an invisible stand-in
 * field (keyboard up), and the sheet then moves the focus to the amount
 * (keyboard stays up). Desktop browsers do not need this and never get it.
 */
let standIn: HTMLInputElement | null = null
let timer: ReturnType<typeof setTimeout> | null = null

function touchScreen(): boolean {
  return typeof window.matchMedia === 'function' && window.matchMedia('(pointer: coarse)').matches
}

/** Call synchronously inside the tap that opens the sheet. */
export function holdKeyboard(): void {
  if (!touchScreen()) return
  releaseKeyboard()
  const el = document.createElement('input')
  el.setAttribute('aria-hidden', 'true')
  el.setAttribute('tabindex', '-1')
  el.inputMode = 'decimal'
  // 16px so iOS does not zoom; out of sight but not display:none (that cannot take focus).
  el.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;font-size:16px;border:0;padding:0'
  document.body.appendChild(el)
  el.focus()
  standIn = el
  // If the sheet never takes over (it failed to load), let the keyboard go.
  timer = setTimeout(releaseKeyboard, 5000)
}

/** The real field has the focus now (or the sheet gave up): remove the stand-in. */
export function releaseKeyboard(): void {
  if (timer) clearTimeout(timer)
  timer = null
  standIn?.remove()
  standIn = null
}
