import { describe, expect, it } from 'vitest'
import { ruleMessages } from '@/copy/errors'
import schemaSource from '@/api/schema.gen.ts?raw'

/**
 * Every 422 `rule_violation` the mock backend can send names a rule from
 * openapi's closed set (`RuleName` in schema.gen.ts), and every rule in that
 * set has a Chinese sentence. The mock once sent names the backend never
 * does (e.g. `ai_photo_on_place`), so the page showed the generic line.
 */
function closedSet(): string[] {
  const line = /RuleName: ((?:"[a-z0-9_]+"(?: \| )?)+);/.exec(schemaSource)
  if (!line?.[1]) throw new Error('RuleName not found in schema.gen.ts')
  return [...line[1].matchAll(/"([a-z0-9_]+)"/g)].map((m) => m[1] ?? '')
}

const mockSources = import.meta.glob(['./**/*.ts', '!./**/*.test.ts'], {
  query: '?raw',
  import: 'default',
  eager: true,
}) as Record<string, string>

function mockRules(): Map<string, string> {
  const found = new Map<string, string>()
  for (const [file, src] of Object.entries(mockSources)) {
    for (const m of src.matchAll(/\brule: '([a-z0-9_]+)'/g)) found.set(m[1] ?? '', file)
  }
  return found
}

describe('rule_violation rule names', () => {
  const closed = closedSet()

  it('reads the closed set from schema.gen.ts', () => {
    expect(closed.length).toBeGreaterThan(20)
    expect(closed).toContain('split_total')
  })

  it('the mock backend only sends rules from the closed set', () => {
    const rules = mockRules()
    expect(rules.size).toBeGreaterThan(10)
    const outside = [...rules].filter(([rule]) => !closed.includes(rule)).map(([rule, file]) => `${rule} (${file})`)
    expect(outside).toEqual([])
  })

  it('every rule in the closed set has a Chinese sentence', () => {
    const missing = closed.filter((r) => !(ruleMessages as Record<string, string>)[r])
    expect(missing).toEqual([])
    for (const r of closed) expect((ruleMessages as Record<string, string>)[r]).toMatch(/[\u4e00-\u9fff]/)
  })
})
