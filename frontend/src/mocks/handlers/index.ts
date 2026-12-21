import { albumHandlers } from './album'
import { attachmentHandlers } from './attachments'
import { aiHandlers } from './ai'
import { authHandlers } from './auth'
import { bookHandlers } from './books'
import { bookingHandlers } from './bookings'
import { bookReaderHandlers } from './bookReader'
import { candidateHandlers } from './candidates'
import { changeHandlers } from './changes'
import { historyHandlers } from './history'
import { inviteHandlers } from './invites'
import { itineraryHandlers } from './itinerary'
import { ledgerHandlers } from './ledger'
import { settingsHandlers } from './settings'

/** Endpoints from docs/contract/api.md (milestones 1 and 2). Add new areas as new files. */
export const handlers = [
  ...authHandlers,
  ...bookHandlers,
  ...itineraryHandlers,
  ...candidateHandlers,
  ...bookingHandlers,
  ...changeHandlers,
  ...inviteHandlers,
  ...ledgerHandlers,
  ...settingsHandlers,
  ...attachmentHandlers,
  ...bookReaderHandlers,
  ...aiHandlers,
  ...historyHandlers,
  ...albumHandlers,
]
