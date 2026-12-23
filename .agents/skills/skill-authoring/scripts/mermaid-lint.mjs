#!/usr/bin/env node
// mermaid-lint: checks the syntax of every mermaid chart in Markdown files.
// It runs the pinned @mermaid-lint/cli through npx, so the repository needs no
// package.json. Only syntax is checked (--no-semantic), not whether a chart
// matches the steps around it. Files that never mention "mermaid" are not sent
// to the tool, and when no file does, npx is not started at all.
// Usage: node scripts/mermaid-lint.mjs <file|dir>...
// Directories yield .md files and skip dot-folders and node_modules;
// symlinks are followed once. Explicit files are checked regardless of extension.
// Output: one <path>:<line>:<col>: <message> line per broken chart, then a summary.
// Exit: 0 clean, 1 broken chart, 2 could not run (usage or read error, npx or
// the tool failing, timeout, output that is not the tool's JSON).
import { readdirSync, readFileSync, realpathSync, statSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { basename, extname, join, resolve } from 'node:path'

const USAGE = 'usage: node scripts/mermaid-lint.mjs <file|dir>...\n'
// The exact version keeps a new release from arriving unnoticed; replacing the tool changes only this line.
const TOOL = '@mermaid-lint/cli@0.53.1'
// The first run downloads about 180 MB into the npm cache, so the limit is generous.
const TIMEOUT_MS = 10 * 60 * 1000

function collectFiles(targets) {
  const files = new Set()
  const visited = new Set()
  const walk = (path, explicit = false) => {
    const stat = statSync(path)
    if (!explicit && (basename(path) === 'node_modules' || (stat.isDirectory() && basename(path).startsWith('.')))) return
    const real = realpathSync(path)
    if (visited.has(real)) return
    if (stat.isDirectory()) {
      visited.add(real)
      for (const entry of readdirSync(path).sort()) {
        walk(join(path, entry))
      }
    } else if (stat.isFile()) {
      if (explicit || extname(path).toLowerCase() === '.md') {
        visited.add(real)
        files.add(path)
      }
    } else if (explicit) throw new Error(`not a file or directory: ${path}`)
  }
  for (const target of targets) walk(resolve(target), true)
  return [...files].sort()
}

function runTool(files) {
  const result = spawnSync('npx', ['--yes', TOOL, '--format', 'json', '--no-semantic', ...files], {
    encoding: 'utf8',
    env: { ...process.env, npm_config_ignore_scripts: 'true' },
    timeout: TIMEOUT_MS,
  })
  const failed = `could not run npx ${TOOL}`
  if (result.error) throw new Error(`${failed}: ${result.error.message}`)
  let report
  try {
    report = JSON.parse(result.stdout)
  } catch {
    report = null
  }
  if (![0, 1].includes(result.status) || !Array.isArray(report?.files)) {
    throw new Error(`${failed}: exit ${result.status}, ${result.stderr.trim() || 'no JSON report on stdout'}`)
  }
  const findings = report.files.flatMap((file) => file.diagrams
    .filter((diagram) => !diagram.ok)
    .map(({ error }) => `${file.path}:${error.line}:${error.col}: ${error.message}`))
  if ((result.status === 1) !== (findings.length > 0)) {
    throw new Error(`${failed}: exit ${result.status} but ${findings.length} broken chart(s) in its report`)
  }
  return findings
}

function main(argv) {
  try {
    if (argv.length === 0) throw new Error('at least one file or directory is required')
    const files = collectFiles(argv)
    const charted = files.filter((file) => /mermaid/i.test(readFileSync(file, 'utf8')))
    const findings = charted.length === 0 ? [] : runTool(charted)
    for (const finding of findings) process.stdout.write(`${finding}\n`)
    process.stdout.write(`mermaid-lint: ${files.length} file(s) checked, ${findings.length} finding(s)\n`)
    return findings.length === 0 ? 0 : 1
  } catch (error) {
    process.stderr.write(`mermaid-lint: ${error instanceof Error ? error.message : error}\n${USAGE}`)
    return 2
  }
}

process.exitCode = main(process.argv.slice(2))
