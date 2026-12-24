import { render, screen } from '@testing-library/react'
import { expect, it } from 'vitest'
import { FormFields } from './FormFields'

const form = (saving: boolean) => (
  <FormFields saving={saving}>
    <input aria-label="说明" />
    <input aria-label="备注" />
  </FormFields>
)

it('locks the fields while saving, then gives the focus back to the one I was in', () => {
  const { rerender } = render(form(false))
  const field = screen.getByRole('textbox', { name: '备注' })
  field.focus()
  rerender(form(true))
  expect(field).toBeDisabled()
  // What browsers do to a field that is disabled (jsdom does not).
  field.blur()
  rerender(form(false))
  expect(field).toBeEnabled()
  expect(field).toHaveFocus()
})

it('does not take the focus from where it went meanwhile', () => {
  const page = (saving: boolean) => (
    <>
      {form(saving)}
      <button>关闭面板</button>
    </>
  )
  const { rerender } = render(page(false))
  screen.getByRole('textbox', { name: '备注' }).focus()
  rerender(page(true))
  screen.getByRole('button').focus()
  rerender(page(false))
  expect(screen.getByRole('button')).toHaveFocus()
})
