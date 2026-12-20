/**
 * Milestone 3 shapes for history (snapshots, compare, restore), taken from the
 * generated openapi types (schema.gen.ts) so they cannot drift from the server.
 */
import type { components } from './schema.gen'

type S = components['schemas']

/** A snapshot as GET /snapshots lists it. A 定稿 that is no longer current keeps kind `final`. */
export type SnapshotEntry = S['Snapshot']

/**
 * POST /snapshots: a name (1–80 characters) and, on the web only, `final: true`
 * to save it as the 定稿 at once, in one change set (0.7.0). openapi-typescript
 * marks the defaulted `final` as required; the server takes it left out as false.
 */
export type CreateSnapshotBody = Omit<S['CreateSnapshotInput'], 'final'> & { final?: boolean }

/** POST /snapshots/{id}/set-final. `name` is required when the source has none (automatic snapshots). */
export type SetFinalBody = S['SetFinalSnapshotInput']

/** Things a comparison is made of. `day` is a day's own fields (city, title, 配图), addressed by `date`. */
export type CompareEntity = S['HistoryEntity']

/** One difference. `version` is the thing's current version (0 when it is gone now): send it back as If-Match. */
export type CompareEntry = S['CompareEntry']

/** Days by date, then `bookings`, `ledger`, `pages`. The server's `label` is not shown: the page words `key`. */
export type CompareSection = S['CompareSection']

/**
 * GET /compare. `change_sets` lists the change sets the returned entries point
 * at (visible ones only, first referenced first); an entry's `change_set_id`
 * may be null when the server cannot tell which change made it.
 */
export type CompareResult = S['Compare']

/** One change set behind a comparison: who, via AI or not, its note (null when not to be shown) and when. */
export type CompareChangeSet = S['CompareChangeSet']

/**
 * How a difference is shown. The server says add / remove / modify; the page
 * calls a modify that only changed the date or the order a `move`.
 */
export type CompareEntryKind = CompareEntry['kind'] | 'move'

export type RestoreScope = S['RestoreSnapshotInput']['scopes'][number]

/** POST /compare/restore: one thing (`entity_id`, or `date` for a day) from a snapshot, or a whole change set. */
export type RestoreDifferenceBody = S['RestoreDifferenceInput']

export type RestoreSkipped = S['RestoreSkipped']
export type RestoreSkipReason = RestoreSkipped['reason']

/** POST /compare/restore and POST /snapshots/{id}/restore. `change_set_id` is null when nothing was restored. */
export type RestoreResult = S['RestoreResult']

/** A single restore's 409: what the thing looks like now. */
export type RestoreCurrent = S['RestoreCurrent']

/** An operation of a held set that confirming could not apply. */
export type SkippedOp = S['SkippedOp']
