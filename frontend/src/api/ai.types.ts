/**
 * Milestone 3: an AI connection as GET /me/ai-connections returns it, taken
 * from the generated openapi types (schema.gen.ts).
 */
import type { components } from './schema.gen'

export type AiConnection = components['schemas']['AIConnection']

/**
 * PATCH /me/ai-connections/{id}: any of these. The server would take
 * `access: read` with `can_create_books: true`, but opening a book needs
 * write access, so the page never sends that pair.
 */
export type AiConnectionPatch = components['schemas']['AIConnectionPatch']
