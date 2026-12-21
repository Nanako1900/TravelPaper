import { Navigate, useParams } from 'react-router'
import { useItem } from '@/api/items'
import { routes } from '@/app/paths'
import { LoadingRegion, Skeleton } from '@/components/ui'
import { useBookId } from './useBookId'

/**
 * /b/:bookId/items/:itemId → that item's detail on its day. For links that
 * know only the item (a decision_due 提醒, whose date is the deadline). When
 * it cannot be read (gone, or offline) it leads to the itinerary.
 */
export function ItemByIdRedirect() {
  const bookId = useBookId()
  const itemId = useParams().itemId ?? ''
  const item = useItem(bookId, itemId)
  if (item.data) return <Navigate to={routes.item(bookId, item.data.date, item.data.id)} replace />
  if (item.isError) return <Navigate to={routes.itinerary(bookId)} replace />
  return (
    <LoadingRegion>
      <Skeleton className="mx-page mt-6 h-16" />
    </LoadingRegion>
  )
}
