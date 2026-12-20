/**
 * All user-facing Chinese lives under src/copy (AGENTS.md 红线 10).
 * One file per page or area; components import `copy` and never inline strings.
 * Parameterised strings are functions so word order stays in Chinese hands.
 */
import { activity } from './activity'
import { attachments } from './attachments'
import { ai } from './ai'
import { attention } from './attention'
import { book } from './book'
import { bookings } from './bookings'
import { common, nav, phase } from './common'
import { errorCopy, errorMessages, ruleMessages } from './errors'
import { history } from './history'
import { home } from './home'
import { inbox } from './inbox'
import { itinerary } from './itinerary'
import { join } from './join'
import { ledger } from './ledger'
import { newBook } from './newBook'
import { offline } from './offline'
import { photos } from './photos'
import { placeholder } from './placeholder'
import { route } from './route'
import { settings } from './settings'
import { taxRefunds } from './taxRefunds'
import { today } from './today'
import { ui } from './ui'

export const copy = {
  common,
  nav,
  phase,
  errors: errorMessages,
  rules: ruleMessages,
  error: errorCopy,
  ui,
  home,
  today,
  placeholder,
  itinerary,
  route,
  bookings,
  activity,
  newBook,
  join,
  attention,
  ledger,
  taxRefunds,
  settings,
  attachments,
  photos,
  inbox,
  book,
  ai,
  history,
  offline,
}
