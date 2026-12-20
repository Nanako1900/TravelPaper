import { loginErrorText } from './loginError'

/** Why the login just failed, in words (its own chunk: rare, and the words stay out of the entry). */
export function LoginErrorNote({ code }: { code: string }) {
  return (
    <p role="alert" className="mx-page mt-4 mb-0 rounded-control bg-attention-soft p-3 text-secondary text-attention">
      {loginErrorText(code)}
    </p>
  )
}
