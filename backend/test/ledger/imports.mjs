// Resolve the same TS imports as Vite without starting a server or
// installing frontend dependencies. The reference tree stays read-only.
export async function resolve(specifier, context, nextResolve) {
  if (specifier.startsWith('@/')) {
    return nextResolve(new URL('../../../frontend/src/' + specifier.slice(2) + '.ts', import.meta.url).href, context)
  }
  if (specifier.startsWith('.') && context.parentURL?.endsWith('.ts') && !specifier.endsWith('.ts')) {
    return nextResolve(specifier + '.ts', context)
  }
  return nextResolve(specifier, context)
}
