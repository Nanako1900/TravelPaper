import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { Choice, Field, FieldGroup } from './Field'
import { inputClass } from './fieldStyles'

describe('Field', () => {
  it('labels the control and links its hint', () => {
    render(
      <Field label="标题" hint="最多 80 字">
        {(f) => <input {...f} className={inputClass} />}
      </Field>,
    )
    const input = screen.getByRole('textbox', { name: '标题' })
    expect(input).toHaveAttribute('aria-invalid', 'false')
    expect(input).toHaveAccessibleDescription('最多 80 字')
  })

  it('marks the control invalid and links hint and error', () => {
    render(
      <Field label="标题" hint="最多 80 字" error="写个标题">
        {(f) => <input {...f} />}
      </Field>,
    )
    const input = screen.getByRole('textbox', { name: '标题' })
    expect(input).toHaveAttribute('aria-invalid', 'true')
    expect(input).toHaveAccessibleDescription('最多 80 字 写个标题')
    expect(screen.getByRole('alert')).toHaveTextContent('写个标题')
  })
})

describe('FieldGroup and Choice', () => {
  it('groups choices under a legend with a linked hint and error', async () => {
    const user = userEvent.setup()
    render(
      <FieldGroup legend="谁去" hint="不选就是所有人" error="至少选一个人">
        <Choice type="checkbox" checked={false} label="小禾" onChange={() => undefined} />
      </FieldGroup>,
    )
    const group = screen.getByRole('group', { name: '谁去' })
    expect(group).toHaveAccessibleDescription('不选就是所有人 至少选一个人')
    const box = screen.getByRole('checkbox', { name: '小禾' })
    await user.click(box)
    expect(box.closest('label')).toHaveClass('min-h-target')
  })
})
