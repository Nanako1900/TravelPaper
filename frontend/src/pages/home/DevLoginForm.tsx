import { zodResolver } from '@hookform/resolvers/zod'
import { useId } from 'react'
import { useForm } from 'react-hook-form'
import { z } from 'zod'
import { useDevLogin } from '@/api/me'
import { Button, Card } from '@/components/ui'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'

const t = copy.home.devLogin

/** The reference form: zod schema → react-hook-form → labelled inputs with linked errors. */
const schema = z.object({
  name: z.string().trim().min(1, t.nameRequired).max(20, t.nameTooLong),
})
type Values = z.infer<typeof schema>

/** POST /auth/dev-login. Only rendered when import.meta.env.DEV. */
export function DevLoginForm() {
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
          className="min-h-target rounded-control border border-line-strong bg-surface px-3 text-body"
          {...register('name')}
        />
        {message && (
          <p id={errorId} role="alert" className="m-0 text-secondary text-payable">
            {message}
          </p>
        )}
        <Button type="submit" disabled={login.isPending}>
          {t.submit}
        </Button>
      </form>
    </Card>
  )
}
