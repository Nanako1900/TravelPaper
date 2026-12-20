import { queryOptions, useQuery } from '@tanstack/react-query'
import { getAllPages } from './client'
import { keys } from './keys'
import type { Attention, ListResponse } from './types'

/** GET /me/attention — 和我有关的提醒, across every book. Word them with lib/attention. */
export const attentionQuery = () =>
  queryOptions({
    queryKey: keys.attention,
    queryFn: ({ signal }): Promise<ListResponse<Attention>> => getAllPages<Attention>('/me/attention', { signal }),
  })

export function useAttention() {
  return useQuery(attentionQuery())
}
