import { useQuery } from '@tanstack/react-query'
import { getJson } from './client'
import { keys } from './keys'
import type { Attention, ListResponse } from './types'

/** GET /me/attention — 和我有关的提醒, across every book. Word them with lib/attention. */
export function useAttention() {
  return useQuery({
    queryKey: keys.attention,
    queryFn: ({ signal }) => getJson<ListResponse<Attention>>('/me/attention', { signal }),
  })
}
