import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { getJson, request } from './client'
import { keys } from './keys'
import type { DateString, Id, Member } from './types'

const enc = encodeURIComponent

/**
 * GET /invites/{token} — contract v0.2. Supersedes `InviteCover` in types.ts
 * until the generated openapi types replace both.
 */
export interface InviteCover {
  title: string
  start_date: DateString
  end_date: DateString
  invited_by: string
  /** People already in the book. */
  members: Pick<Member, 'name' | 'color'>[]
  /** Names nobody has claimed yet. */
  unclaimed: Pick<Member, 'id' | 'name' | 'color'>[]
  /** The book's id when the visitor is logged in and already a member; otherwise null. */
  my_book_id: Id | null
}

export type UnclaimedMember = InviteCover['unclaimed'][number]

/** POST /invites/{token}/accept answer (200 when already a member, same shape). */
export interface AcceptInviteResult {
  book_id: Id
  member_id: Id
}

/** 422 `rule_violation` rule when the chosen name was claimed by someone else first. */
export const MEMBER_ALREADY_CLAIMED = 'member_already_claimed'

/** Works without login (api.md). Re-read after login so `my_book_id` reflects the viewer. */
export function useInviteCover(token: string) {
  return useQuery({
    queryKey: keys.inviteCover(token),
    queryFn: ({ signal }) => getJson<InviteCover>(`/invites/${enc(token)}`, { signal }),
  })
}

/** Claim `member`, or omit it to join under the account's name. */
export interface AcceptInviteInput {
  member?: UnclaimedMember
}

/** POST /invites/{token}/accept: body `{ member_id }` to claim, `{}` to join as the account. */
export async function acceptInvite(token: string, { member }: AcceptInviteInput): Promise<AcceptInviteResult> {
  const res = await request<AcceptInviteResult>(`/invites/${enc(token)}/accept`, {
    method: 'POST',
    body: member ? { member_id: member.id } : {},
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
