import { authHandlers } from './auth'
import { bookHandlers } from './books'
import { bookingHandlers } from './bookings'
import { changeHandlers } from './changes'
import { inviteHandlers } from './invites'
import { itineraryHandlers } from './itinerary'

/** Milestone-1 endpoints from docs/contract/api.md. Add new areas as new files. */
export const handlers = [
  ...authHandlers,
  ...bookHandlers,
  ...itineraryHandlers,
  ...bookingHandlers,
  ...changeHandlers,
  ...inviteHandlers,
]
