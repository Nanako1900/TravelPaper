/** Every error code in docs/contract/openapi.yaml, plus two client-side ones below. */
export const API_ERROR_CODES = [
  'invalid_request',
  'unauthenticated',
  'forbidden',
  'human_only',
  'not_found',
  'version_conflict',
  'needs_second_approval',
  'book_archived',
  'method_not_allowed',
  'rule_violation',
  'payload_too_large',
  'rate_limited',
  'internal',
  'unavailable',
] as const

export type ServerErrorCode = (typeof API_ERROR_CODES)[number]
/** `network`: the request never got an answer. `unknown`: an answer we could not read. */
export type ApiErrorCode = ServerErrorCode | 'network' | 'unknown'

export interface ApiErrorDetails {
  /** invalid_request */
  fields?: string[]
  /** version_conflict: the latest version of the entity */
  current?: unknown
  /** rule_violation */
  rule?: string
  [key: string]: unknown
}

/**
 * The one error type the API layer throws. `message` is the backend's English
 * phrase, for developers only — never render it; map `code` with lib/errors.ts.
 */
export class ApiError extends Error {
  readonly status: number
  readonly code: ApiErrorCode
  readonly details: ApiErrorDetails

  constructor(status: number, code: ApiErrorCode, message: string, details: ApiErrorDetails = {}) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

export function isApiError(err: unknown): err is ApiError {
  return err instanceof ApiError
}

function isServerCode(code: unknown): code is ServerErrorCode {
  return typeof code === 'string' && (API_ERROR_CODES as readonly string[]).includes(code)
}

/** Parse `{ "error": { code, message, details } }`; anything else becomes `unknown`. */
export function parseErrorEnvelope(status: number, body: unknown): ApiError {
  if (body && typeof body === 'object' && 'error' in body) {
    const e = (body as { error: unknown }).error
    if (e && typeof e === 'object') {
      const { code, message, details } = e as Record<string, unknown>
      const safeDetails = details && typeof details === 'object' ? (details as ApiErrorDetails) : {}
      return new ApiError(
        status,
        isServerCode(code) ? code : 'unknown',
        typeof message === 'string' ? message : 'error',
        safeDetails,
      )
    }
  }
  return new ApiError(status, 'unknown', `http ${status}`)
}
