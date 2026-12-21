// 把网页版的全部文案（frontend/src/copy/*.ts）导出成 App 的 String Catalog 和带类型的 Swift 访问器。
//
// 两边的说法因此逐字一致（设计文档 §2「文案」、§11）。网页改了文案，重新运行这个脚本；
// CI 用 --check 确认 App 里提交的版本和网页现在的一致。
//
//   node ios/Tools/Copy/export-copy.mjs          写 Localizable.xcstrings 和 Copy.generated.swift
//   node ios/Tools/Copy/export-copy.mjs --check  只比较，不一致时退出码为 1
//
// 键名是「导出名.路径」，例如 home.daysCount、errorMessages.not_found、ui.leg.modes.walk。
// 网页里带参数的文案是函数：用占位参数调用一次，得到 %1$@、%2$@ 这样的格式串。
// 函数的结果里缺了某个参数（参数只用于判断或计算），就不导出，写进 Copy.generated.swift 的
// 「需要在 Swift 里拼」清单里，由 App 自己用导出的其他文案拼。
// 只在 App 里用的少量文案放在 ios/TravelPaper/Resources/copy-ios.json，同样进 String Catalog。
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, resolve } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const ios = resolve(here, '../..')
const frontend = resolve(ios, '../frontend')
const catalogPath = resolve(ios, 'TravelPaper/Resources/Localizable.xcstrings')
const swiftPath = resolve(ios, 'TravelPaper/Resources/Copy.generated.swift')
const iosOnlyPath = resolve(ios, 'TravelPaper/Resources/copy-ios.json')
const check = process.argv.includes('--check')

const require = createRequire(resolve(frontend, 'package.json'))
const { createServer } = await import(pathToFileURL(require.resolve('vite')).href)
const vite = await createServer({
  root: frontend,
  configFile: false,
  logLevel: 'error',
  appType: 'custom',
  server: { middlewareMode: true, hmr: false, ws: false, watch: null },
  resolve: { alias: { '@': resolve(frontend, 'src') } },
})

const strings = new Map() // key -> value
const skipped = [] // keys of functions whose output does not carry every argument

const placeholder = (i) => `\u0001${i}\u0002`
const toFormat = (s) => s.replace(/%/g, '%%').replace(/\u0001(\d+)\u0002/g, (_, i) => `%${Number(i) + 1}$@`)

function walk(prefix, value) {
  if (typeof value === 'string') {
    strings.set(prefix, value.replace(/%/g, '%%'))
  } else if (typeof value === 'function') {
    const n = value.length
    let out
    try {
      out = value(...Array.from({ length: n }, (_, i) => placeholder(i)))
    } catch {
      out = undefined
    }
    const complete =
      typeof out === 'string' && !/undefined|NaN|\[object/.test(out) && Array.from({ length: n }, (_, i) => out.includes(placeholder(i))).every(Boolean)
    if (complete) strings.set(prefix, toFormat(out))
    else skipped.push(prefix)
  } else if (Array.isArray(value)) {
    value.forEach((v, i) => walk(`${prefix}.${i}`, v))
  } else if (value && typeof value === 'object') {
    for (const [k, v] of Object.entries(value)) walk(`${prefix}.${k}`, v)
  }
}

const files = readdirSync(resolve(frontend, 'src/copy'))
  .filter((f) => f.endsWith('.ts') && !f.endsWith('.test.ts') && f !== 'index.ts')
  .sort()
for (const file of files) {
  const mod = await vite.ssrLoadModule(`/src/copy/${file}`)
  for (const name of Object.keys(mod).sort()) walk(name, mod[name])
}
await vite.close()

const iosOnly = JSON.parse(readFileSync(iosOnlyPath, 'utf8'))
for (const [k, v] of Object.entries(iosOnly)) {
  if (k.startsWith('_')) continue
  if (strings.has(k)) throw new Error(`copy-ios.json repeats a web key: ${k}`)
  strings.set(k, v)
}

const keys = [...strings.keys()].sort()

// String Catalog（Xcode 的 .xcstrings），只有简体中文。
const catalog = {
  sourceLanguage: 'zh-Hans',
  strings: Object.fromEntries(
    keys.map((k) => [
      k,
      {
        extractionState: 'manual',
        localizations: { 'zh-Hans': { stringUnit: { state: 'translated', value: strings.get(k) } } },
      },
    ]),
  ),
  version: '1.0',
}
const catalogText = JSON.stringify(catalog, null, 2) + '\n'

// Swift 访问器：Copy.home.title、Copy.home.daysCount("5")。键不是合法标识符时用 Copy.newBook.currencies["JPY"]。
const tree = {}
for (const k of keys) {
  const parts = k.split('.')
  let node = tree
  for (const p of parts.slice(0, -1)) node = node[p] ??= {}
  node[parts.at(-1)] = k
}
const SWIFT_KEYWORDS = new Set(['default', 'case', 'class', 'struct', 'enum', 'func', 'import', 'in', 'is', 'let', 'var',
  'return', 'self', 'static', 'switch', 'where', 'while', 'for', 'if', 'else', 'do', 'try', 'catch', 'throw', 'true',
  'false', 'nil', 'protocol', 'extension', 'init', 'deinit', 'subscript', 'operator', 'repeat', 'break', 'continue',
  'guard', 'defer', 'internal', 'private', 'public', 'open', 'fileprivate', 'inout', 'Type', 'Self', 'Any', 'some',
  'any', 'as', 'super', 'throws', 'rethrows', 'associatedtype', 'typealias', 'fallthrough'])
const ident = (s) => (/^[A-Za-z_][A-Za-z0-9_]*$/.test(s) ? (SWIFT_KEYWORDS.has(s) ? `\`${s}\`` : s) : null)
const argCount = (v) => new Set([...v.matchAll(/%(\d+)\$@/g)].map((m) => m[1])).size

function emit(node, name, indent, path) {
  const pad = '    '.repeat(indent)
  const lines = [`${pad}enum ${name} {`]
  lines.push(`${pad}    static subscript(_ key: String) -> String { L("${path}.\\(key)") }`)
  for (const [k, v] of Object.entries(node)) {
    const id = ident(k)
    if (typeof v === 'string') {
      if (!id) continue
      const n = argCount(strings.get(v))
      if (n === 0) lines.push(`${pad}    static var ${id}: String { L("${v}") }`)
      else {
        const params = Array.from({ length: n }, (_, i) => `_ a${i + 1}: some CustomStringConvertible`).join(', ')
        const args = Array.from({ length: n }, (_, i) => `a${i + 1}`).join(', ')
        lines.push(`${pad}    static func ${id}(${params}) -> String { L("${v}", ${args}) }`)
      }
    } else {
      const typeName = id && !id.startsWith('`') ? id : `_${k.replace(/[^A-Za-z0-9_]/g, '_')}`
      lines.push(...emit(v, typeName, indent + 1, `${path}.${k}`))
    }
  }
  lines.push(`${pad}}`)
  return lines
}

const swiftLines = [
  '// 由 ios/Tools/Copy/export-copy.mjs 从 frontend/src/copy 生成，不要手改。',
  '// swiftlint:disable all',
  '',
  '/// 全部界面文案。值在 Localizable.xcstrings 里，键与网页 src/copy 的导出名和路径相同。',
  'enum Copy {',
]
for (const [name, node] of Object.entries(tree)) {
  if (typeof node === 'string') continue
  swiftLines.push(...emit(node, ident(name) ?? `_${name}`, 1, name))
}
swiftLines.push('}', '')
swiftLines.push('/// 网页里参数只用于判断或计算的文案函数，没有导出；App 用导出的其他文案自己拼。')
swiftLines.push('enum CopyNotExported {')
swiftLines.push('    static let keys: [String] = [')
for (const k of skipped.sort()) swiftLines.push(`        "${k}",`)
swiftLines.push('    ]', '}', '')
const swiftText = swiftLines.join('\n')

if (check) {
  const same = (p, t) => {
    try {
      return readFileSync(p, 'utf8') === t
    } catch {
      return false
    }
  }
  if (!same(catalogPath, catalogText) || !same(swiftPath, swiftText)) {
    console.error('copy is stale: run node ios/Tools/Copy/export-copy.mjs')
    process.exit(1)
  }
  console.log(`copy matches frontend/src/copy (${keys.length} strings)`)
} else {
  writeFileSync(catalogPath, catalogText)
  writeFileSync(swiftPath, swiftText)
  console.log(`wrote ${keys.length} strings, ${skipped.length} functions left to Swift`)
}
