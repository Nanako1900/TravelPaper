import { loginErrorCopy } from '@/copy/loginError'

/**
 * The words for a `login_error` code: `server_error`, `temporarily_unavailable`
 * and `authorization_failed` are documented; anything else gets the general
 * sentence. The code itself is never shown.
 */
export function loginErrorText(code: string): string {
  const words = loginErrorCopy.codes
  return (Object.hasOwn(words, code) ? words[code] : undefined) ?? loginErrorCopy.other
}
