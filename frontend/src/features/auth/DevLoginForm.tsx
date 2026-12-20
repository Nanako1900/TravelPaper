import { zodResolver } from '@hookform/resolvers/zod'
import { useId, useState } from 'react'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { useDevLogin } from '@/api/me'
import { Button, Card, inputClass } from '@/components/ui'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'
import { nameField } from '@/lib/names'
import { peopleMore } from '@/copy/peopleMore'

/**
 * The reference form: zod schema → react-hook-form → labelled inputs with linked errors.
 * Built on first use, so the module has no top-level side effects: production
 * builds, where `import.meta.env.DEV && <DevLoginForm />` is dead code, drop
 * it (and zod with it) from the first-screen chunk.
 */
function devLoginSchema() {
  const t = copy.home.devLogin
  return z.object({
    name: nameField({ required: t.nameRequired, tooLong: t.nameTooLong, invalid: peopleMore.nameInvalid }),
  })
}
type Values = z.infer<ReturnType<typeof devLoginSchema>>

/** POST /auth/dev-login. Only rendered when import.meta.env.DEV (我的旅书, 邀请, 开一本). */
export function DevLoginForm() {
  const t = copy.home.devLogin
  const [schema] = useState(devLoginSchema)
  const inputId = useId()
  const errorId = useId()
  const login = useDevLogin()
  const { register, handleSubmit, formState } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { name: '' },
  })
  const fieldError = formState.errors.name?.message
  const message = fieldError ?? (login.error ? errorText(login.error) : undefined)

  return (
    <Card as="section" aria-labelledby={`${inputId}-h`} className="flex flex-col gap-3">
      <h2 id={`${inputId}-h`} className="m-0 text-secondary font-semibold text-ink-2">
        {t.heading}
      </h2>
      <form className="flex flex-col gap-3" noValidate onSubmit={handleSubmit((v) => login.mutate(v.name))}>
        <label htmlFor={inputId} className="text-secondary text-ink-2">
          {t.name}
        </label>
        <input
          id={inputId}
          autoComplete="off"
          aria-invalid={Boolean(fieldError)}
          aria-describedby={message ? errorId : undefined}
          className={inputClass}
          {...register('name')}
        />
        {message && (
          <p id={errorId} role="alert" className="m-0 text-secondary text-payable">
            {message}
          </p>
        )}
        <Button type="submit" busy={login.isPending}>
          {t.submit}
        </Button>
      </form>
    </Card>
  )
}
