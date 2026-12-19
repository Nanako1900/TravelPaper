import { useState, type MouseEvent } from 'react'
import { expensesCsvUrl, fetchExpensesCsv } from '@/api/expenses'
import type { Book } from '@/api/types'
import { useUndoToast } from '@/components/ui'
import { copy } from '@/copy'
import { errorText } from '@/lib/errors'

const t = copy.ledger.list

/** A file name without characters file systems refuse. */
function fileName(title: string): string {
  return t.csvFile(title.replace(/[\\/:*?"<>|]+/g, ' ').trim())
}

/**
 * 导出 CSV (product design §6.7). A real link to GET /books/{id}/expenses.csv;
 * with JavaScript it is fetched through the API so errors are shown in words
 * and the file gets the book's name.
 */
export function ExportCsvLink({ book }: { book: Book }) {
  const toast = useUndoToast()
  const [busy, setBusy] = useState(false)
  const name = fileName(book.title)

  const onClick = (e: MouseEvent<HTMLAnchorElement>) => {
    e.preventDefault()
    if (busy) return
    setBusy(true)
    fetchExpensesCsv(book.id)
      .then((blob) => {
        const url = URL.createObjectURL(blob)
        const a = document.createElement('a')
        a.href = url
        a.download = name
        a.click()
        URL.revokeObjectURL(url)
        toast.show({ message: t.csvDone })
      })
      .catch((err: unknown) => toast.show({ message: errorText(err) }))
      .finally(() => setBusy(false))
  }

  return (
    <a
      href={expensesCsvUrl(book.id)}
      download={name}
      onClick={onClick}
      aria-busy={busy || undefined}
      className="flex min-h-target items-center text-secondary font-semibold"
    >
      {busy ? t.csvBusy : t.csv}
    </a>
  )
}
