import { useParams } from 'react-router'

/** The `:bookId` of the current in-book route. Only valid under <BookLayout>. */
export function useBookId(): string {
  const { bookId } = useParams<{ bookId: string }>()
  if (!bookId) throw new Error('useBookId used outside /b/:bookId')
  return bookId
}
