/**
 * Switches the mock backend into a state a page must handle.
 *  - default     the 示例之旅, logged in
 *  - logged-out  GET /me answers 401
 *  - empty       logged in, no books
 *  - error       GET /books and GET /books/{id} answer 500 `internal`
 *  - slow        every answer waits 1.5 s (to look at skeletons)
 *  - departures  the 示例之旅 after 小禾 left, with transfers for each 0.7.0 right (fixtures/departures.ts)
 *  - payee       the 示例之旅 as 小禾, whom the others owe, with the 0.13.0 reminders and refunds (fixtures/payee.ts)
 *
 * In the browser: localStorage.setItem('tp:mock-scenario', 'error'); reload.
 * In tests: setScenario('error').
 */
export type Scenario = 'default' | 'logged-out' | 'empty' | 'error' | 'slow' | 'departures' | 'payee'

export const SCENARIO_STORAGE_KEY = 'tp:mock-scenario'

let current: Scenario = 'default'

export function setScenario(s: Scenario): void {
  current = s
}

export function scenario(): Scenario {
  return current
}
