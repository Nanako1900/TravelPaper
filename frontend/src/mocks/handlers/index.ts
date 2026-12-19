import { aiHandlers } from './ai'
import { authHandlers } from './auth'
import { bookHandlers } from './books'
import { bookingHandlers } from './bookings'
import { changeHandlers } from './changes'
import { historyHandlers } from './history'
import { inviteHandlers } from './invites'
import { itineraryHandlers } from './itinerary'
import { ledgerHandlers } from './ledger'

/** Endpoints from docs/contract/api.md (milestones 1 and 2). Add new areas as new files. */
export const handlers = [
  ...authHandlers,
  ...bookHandlers,
  ...itineraryHandlers,
  ...bookingHandlers,
  ...changeHandlers,
  ...inviteHandlers,
  ...ledgerHandlers,
  ...aiHandlers,
  ...historyHandlers,
]
