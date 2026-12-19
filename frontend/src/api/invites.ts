import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import { keys } from './keys'
import type { Id, InviteCover, Member } from './types'

const enc = encodeURIComponent

/** A name nobody has claimed yet, as listed on the cover. */
export type UnclaimedMember = InviteCover['unclaimed'][number] & {
  /**
   * ASSUMPTION: the member's version, so claiming it can send `If-Match`
   * (contract decision: action-style POSTs on an existing entity send it).
   * Optional until openapi.yaml says whether the cover carries it.
   */
  version?: number
}

/**
 * GET /invites/{token}. `InviteCover` in types.ts plus fields the pages need.
 * ASSUMPTION — every added field below is a guess until openapi.yaml lands:
 *  - `members`: who is already in the book, for "X 和 Y 已经在书里了" (product design §4.1 封面).
 *  - `joined` / `book_id`: when the viewer is logged in and already a member, so
 *    the claim step can go straight to the book. Absent for anonymous viewers.
 */
export interface InviteCoverView extends Omit<InviteCover, 'unclaimed'> {
  unclaimed: UnclaimedMember[]
  members?: Pick<Member, 'id' | 'name' | 'color' | 'claimed'>[]
  joined?: boolean
  book_id?: Id
}

/** Works without login (api.md). Re-read after login so `joined` reflects the viewer. */
export function useInviteCover(token: string) {
  return useQuery({
    queryKey: keys.inviteCover(token),
    queryFn: ({ signal }) => getJson<InviteCoverView>(`/invites/${enc(token)}`, { signal }),
  })
}

/** Claim `member`, or omit it to join under the account's name. */
export interface AcceptInviteInput {
  member?: UnclaimedMember
}

/**
 * POST /invites/{token}/accept.
 * ASSUMPTION: body `{ member_id }` (omitted = join with the account's name);
 * answer is the viewer's Member in the book (which carries `book_id`).
 */
export async function acceptInvite(token: string, { member }: AcceptInviteInput): Promise<Member> {
  const res = await request<Member>(`/invites/${enc(token)}/accept`, {
    method: 'POST',
    body: member ? { member_id: member.id } : {},
    ifMatch: member?.version,
  })
  return res.data
}

export function useAcceptInvite(token: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (input: AcceptInviteInput) => acceptInvite(token, input),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: keys.books })
      // The page navigates away; just mark the cover stale for a later visit.
      await qc.invalidateQueries({ queryKey: keys.inviteCover(token), refetchType: 'none' })
    },
  })
}
