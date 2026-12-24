import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import type { AiConnection, AiConnectionPatch } from './ai.types'
import { getAllPages, request } from './client'
import { keys } from './keys'

const enc = encodeURIComponent
const path = '/me/ai-connections'

/** The MCP server's address: this site's origin plus `/mcp` (api.md, architecture.md §6). */
export function mcpAddress(origin: string = globalThis.location?.origin ?? ''): string {
  return `${origin}/mcp`
}

/** GET /me/ai-connections — the viewer's own connections, every page. */
export function useAiConnections() {
  return useQuery({
    queryKey: keys.aiConnections,
    queryFn: ({ signal }) => getAllPages<AiConnection>(path, { signal }),
  })
}

/** Put a connection the server answered with in the cache, unless a newer one is there already. */
export function putConnectionInCache(qc: QueryClient, conn: AiConnection): void {
  qc.setQueryData<{ items: AiConnection[] }>(keys.aiConnections, (old) =>
    old ? { ...old, items: old.items.map((c) => (c.id === conn.id && c.version < conn.version ? conn : c)) } : old,
  )
}

export interface UpdateAiConnectionInput {
  id: string
  /** The version the user saw. */
  version: number
  patch: AiConnectionPatch
}

/** PATCH /me/ai-connections/{id} — scope and the "改动先等我确认" switch. Web only. */
export function useUpdateAiConnection() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ id, version, patch }: UpdateAiConnectionInput) =>
      (await request<AiConnection>(`${path}/${enc(id)}`, { method: 'PATCH', body: patch, ifMatch: version })).data,
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.aiConnections }),
  })
}

/** DELETE /me/ai-connections/{id} — disconnect now: its token stops working. Cannot be undone. */
export function useDisconnectAi() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async ({ id, version }: { id: string; version: number }) => {
      await request<null>(`${path}/${enc(id)}`, { method: 'DELETE', ifMatch: version })
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.aiConnections }),
  })
}
