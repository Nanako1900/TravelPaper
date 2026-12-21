/**
 * Writes docs/design/reference/README.md: the hand-written guide
 * (readme-text.md, with the findings) plus the generated tables of what was captured.
 */
import { existsSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { componentSpecs } from './components.mjs'
import { NOT_COVERED, SEGMENTS } from './states.mjs'

const here = dirname(fileURLToPath(import.meta.url))

function size(dir) {
  let total = 0
  for (const e of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, e.name)
    total += e.isDirectory() ? size(p) : statSync(p).size
  }
  return total
}

export function writeIndex({ outRoot, results, playwrightVersion }) {
  const text = readFileSync(join(here, 'readme-text.md'), 'utf8')
  const lines = []
  let count = 0
  for (const seg of SEGMENTS) {
    const rows = results.filter((r) => r.state.segment === seg.id)
    if (!rows.length) continue
    lines.push(`### ${seg.title}（\`${seg.id}/\`）`, '')
    lines.push('| 页面 | 状态 | 规格表 | 截图 | 标注图 | 表的行数 |', '|---|---|---|---|---|---|')
    for (const r of rows) {
      const f = `${seg.id}/${r.state.file}`
      if (r.ok) {
        count++
        lines.push(
          `| ${r.state.page} | ${r.state.stateTitle} | [${r.state.file}.md](${f}.md) | [png](${f}.png) | [标注](${f}.annotated.png) | ${r.rows} |`,
        )
      } else lines.push(`| ${r.state.page} | ${r.state.stateTitle} | 生成失败：${r.error} | | | |`)
    }
    lines.push('')
  }
  const comps = ['| 组件 | 规格 | 变体 |', '|---|---|---|']
  for (const c of componentSpecs) {
    if (!existsSync(join(outRoot, 'components', `${c.id}.md`))) continue
    comps.push(
      `| ${c.title} | [components/${c.id}.md](components/${c.id}.md) | ${c.variants.map((v) => v.name).join('；')} |`,
    )
  }
  const missing = ['| 页面 / 状态 | 为什么没有 |', '|---|---|', ...NOT_COVERED.map((m) => `| ${m.what} | ${m.why} |`)]
  const mb = (size(outRoot) / 1024 / 1024).toFixed(1)
  const out = text
    .replace('<!-- states -->', lines.join('\n'))
    .replace('<!-- components -->', comps.join('\n'))
    .replace('<!-- missing -->', missing.join('\n'))
    .replace('<!-- totals -->', `${count} 个页面状态，${componentSpecs.length} 个组件；整个目录约 ${mb} MB。`)
    .replaceAll('<!-- playwright -->', playwrightVersion)
  writeFileSync(join(outRoot, 'README.md'), out)
}
