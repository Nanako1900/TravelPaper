import { Link } from 'react-router'
import { useAiConnections } from '@/api/ai'
import { routes } from '@/app/paths'
import { ai as aiCopy } from '@/copy/ai'
import { aiReach } from './aiReach'

const t = aiCopy.reach

/**
 * One line inviting the viewer to connect their AI to this book, with the
 * way there. While loading or on error it falls back to the plain invitation.
 */
export function ConnectAiLine({ bookId }: { bookId: string }) {
  const connections = useAiConnections()
  const reach = aiReach(connections.data?.items ?? [], bookId)
  const [text, link] =
    reach.kind === 'ready'
      ? [t.ready(reach.client), t.manage]
      : reach.kind === 'notThisBook'
        ? [t.notThisBook, t.addBook]
        : [t.none, t.connect]
  return (
    <p className="m-0 flex flex-wrap items-center gap-x-2 text-secondary text-ink-2">
      <span>{text}</span>
      <Link to={routes.connectAi()} className="inline-flex min-h-target items-center font-semibold">
        {link}
      </Link>
    </p>
  )
}
