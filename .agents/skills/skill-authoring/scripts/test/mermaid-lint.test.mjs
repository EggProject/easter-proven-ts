import test from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const cli = fileURLToPath(new URL('../mermaid-lint.mjs', import.meta.url))
const CHART = '# Sample\n\n```mermaid\nflowchart TD\n    A --> B\n```\n'
// Stands in for npx: records the install-scripts flag and its arguments, then replays a canned answer.
const FAKE_NPX = [
  '#!/bin/sh',
  'printf "%s\\n" "$npm_config_ignore_scripts" "$@" > "$FAKE_NPX_ARGS"',
  'printf "%s" "$FAKE_NPX_STDOUT"',
  'printf "%s" "$FAKE_NPX_STDERR" >&2',
  'exit "$FAKE_NPX_STATUS"',
  '',
].join('\n')
const OK = { line: 3, col: 1, type: 'flowchart', ok: true, warnings: [] }
const BROKEN = {
  line: 3, col: 1, type: 'flowchart', ok: false, warnings: [],
  error: { message: 'arrow needs two dashes', line: 5, col: 7, raw: 'parse error on line 2', suggestion: 'write the arrow with two dashes' },
}
const report = (path, diagram) => JSON.stringify({
  version: '0.53.1',
  files: [{ path, diagrams: [diagram] }],
  summary: { files: 1, diagrams: 1, ok: diagram.ok ? 1 : 0, errors: diagram.ok ? 0 : 1, warnings: 0 },
}, null, 2)

function withFakeNpx(body) {
  const dir = mkdtempSync(join(tmpdir(), 'mermaid-lint-'))
  try {
    const bin = join(dir, 'bin')
    mkdirSync(bin)
    writeFileSync(join(bin, 'npx'), FAKE_NPX, { mode: 0o755 })
    const argsFile = join(dir, 'npx-args.txt')
    const run = (args, { stdout = '', stderr = '', status = 0, script = cli, path = `${bin}:${process.env.PATH}` } = {}) => spawnSync(process.execPath, [script, ...args], {
      encoding: 'utf8',
      env: { ...process.env, PATH: path, FAKE_NPX_ARGS: argsFile, FAKE_NPX_STDOUT: stdout, FAKE_NPX_STDERR: stderr, FAKE_NPX_STATUS: String(status) },
    })
    const calls = () => (existsSync(argsFile) ? readFileSync(argsFile, 'utf8').split('\n').slice(0, -1) : null)
    const write = (name, text) => {
      const file = join(dir, name)
      mkdirSync(dirname(file), { recursive: true })
      writeFileSync(file, text)
      return file
    }
    body({ dir, run, calls, write })
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

test('a clean chart exits 0 with the summary line', () => withFakeNpx(({ run, calls, write }) => {
  const file = write('good.md', CHART)
  const result = run([file], { stdout: report(file, OK) })
  assert.equal(result.status, 0, result.stderr)
  assert.equal(result.stdout, 'mermaid-lint: 1 file(s) checked, 0 finding(s)\n')
  assert.notEqual(calls(), null)
}))

test('a broken chart exits 1 and prints path, line, column and message', () => withFakeNpx(({ run, write }) => {
  const file = write('bad.md', CHART)
  const result = run([file], { stdout: report(file, BROKEN), status: 1 })
  assert.equal(result.status, 1, result.stderr)
  assert.equal(result.stdout, `${file}:5:7: arrow needs two dashes\nmermaid-lint: 1 file(s) checked, 1 finding(s)\n`)
}))

test('npx failing to fetch the tool is could not run, not a broken chart', () => withFakeNpx(({ run, write }) => {
  const file = write('good.md', CHART)
  const result = run([file], { stderr: 'npm error code ETARGET\nnpm error notarget No matching version found\n', status: 1 })
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /could not run/)
  assert.match(result.stderr, /ETARGET/)
}))

test('output that is not the tool JSON is could not run', () => withFakeNpx(({ run, write }) => {
  const file = write('good.md', CHART)
  const result = run([file], { stdout: 'not json', status: 0 })
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /could not run/)
}))

test('a tool exit code that disagrees with its JSON is could not run', () => withFakeNpx(({ run, write }) => {
  const file = write('good.md', CHART)
  const result = run([file], { stdout: report(file, OK), status: 1 })
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /could not run/)
}))

test('without a mermaid mention npx is never started', () => withFakeNpx(({ run, calls, write }) => {
  const file = write('plain.md', '# Plain\n\nNo chart here.\n')
  const result = run([file])
  assert.equal(result.status, 0, result.stderr)
  assert.equal(result.stdout, 'mermaid-lint: 1 file(s) checked, 0 finding(s)\n')
  assert.equal(calls(), null)
}))

test('a path that does not exist is could not run and starts no npx', () => withFakeNpx(({ dir, run, calls }) => {
  const result = run([join(dir, 'missing.md')])
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /usage: node scripts\/mermaid-lint\.mjs /)
  assert.equal(calls(), null)
}))

test('no arguments prints the usage and exits 2', () => withFakeNpx(({ run, calls }) => {
  const result = run([])
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /usage: node scripts\/mermaid-lint\.mjs <file\|dir>\.\.\./)
  assert.equal(calls(), null)
}))

test('a directory sends only .md files that mention mermaid, outside dot-folders and node_modules', () => withFakeNpx(({ dir, run, calls, write }) => {
  const a = write('docs/a.md', CHART)
  const b = write('docs/sub/b.md', CHART)
  const e = write('docs/test/fixtures/e.md', CHART)
  write('docs/plain.md', '# Plain\n')
  write('docs/notes.txt', CHART)
  write('docs/.hidden/c.md', CHART)
  write('docs/node_modules/d.md', CHART)
  const result = run([join(dir, 'docs')], { stdout: report(a, OK) })
  assert.equal(result.status, 0, result.stderr)
  assert.equal(result.stdout, 'mermaid-lint: 4 file(s) checked, 0 finding(s)\n')
  assert.deepEqual(calls().slice(6), [a, b, e])
}))

test('npx gets the pinned tool, JSON output, syntax only and no install scripts', () => withFakeNpx(({ run, calls, write }) => {
  const file = write('good.md', CHART)
  run([file], { stdout: report(file, OK) })
  assert.deepEqual(calls(), ['true', '--yes', '@mermaid-lint/cli@0.53.1', '--format', 'json', '--no-semantic', file])
}))

test('every broken chart in every file of the report is printed in report order', () => withFakeNpx(({ run, calls, write }) => {
  const first = write('first.md', CHART)
  const second = write('second.md', CHART + CHART)
  const later = { ...BROKEN, line: 9, error: { ...BROKEN.error, message: 'node needs a label', line: 11, col: 2 } }
  // The report lists second.md before first.md, the reverse of their path order, so printing in path order would show.
  const stdout = JSON.stringify({
    version: '0.53.1',
    files: [{ path: second, diagrams: [OK, later] }, { path: first, diagrams: [BROKEN] }],
    summary: { files: 2, diagrams: 3, ok: 1, errors: 2, warnings: 0 },
  }, null, 2)
  const result = run([first, second], { stdout, status: 1 })
  assert.equal(result.status, 1, result.stderr)
  assert.equal(result.stdout, `${second}:11:2: node needs a label\n${first}:5:7: arrow needs two dashes\nmermaid-lint: 2 file(s) checked, 2 finding(s)\n`)
  assert.deepEqual(calls().slice(6), [first, second])
}))

test('an explicit file with another extension is still checked', () => withFakeNpx(({ run, calls, write }) => {
  const file = write('notes.txt', CHART)
  const result = run([file], { stdout: report(file, OK) })
  assert.equal(result.status, 0, result.stderr)
  assert.equal(result.stdout, 'mermaid-lint: 1 file(s) checked, 0 finding(s)\n')
  assert.deepEqual(calls().slice(6), [file])
}))

test('a mermaid mention in another letter case is still checked', () => withFakeNpx(({ run, calls, write }) => {
  const text = CHART.replace('mermaid', 'Mermaid')
  assert.doesNotMatch(text, /mermaid/)
  const file = write('capital.md', text)
  const result = run([file], { stdout: report(file, OK) })
  assert.equal(result.status, 0, result.stderr)
  assert.equal(result.stdout, 'mermaid-lint: 1 file(s) checked, 0 finding(s)\n')
  assert.deepEqual(calls().slice(6), [file])
}))

test('a tool exit 0 with a broken chart in its JSON is could not run', () => withFakeNpx(({ run, write }) => {
  const file = write('bad.md', CHART)
  const result = run([file], { stdout: report(file, BROKEN), status: 0 })
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /could not run/)
}))

test('a tool exit code other than 0 or 1 is could not run, even with a JSON report', () => withFakeNpx(({ run, write }) => {
  const file = write('good.md', CHART)
  for (const diagram of [OK, BROKEN]) {
    const result = run([file], { stdout: report(file, diagram), status: 2 })
    assert.equal(result.status, 2, `${diagram.ok ? 'clean' : 'broken'} report`)
    assert.equal(result.stdout, '')
    assert.match(result.stderr, /could not run/)
  }
}))

test('a tool that runs past the time limit is could not run', () => withFakeNpx(({ dir, run, write }) => {
  // The script has no option to shorten its ten-minute limit, and none was asked for, so the test runs a copy with a short one.
  const source = readFileSync(cli, 'utf8')
  const limit = 'const TIMEOUT_MS = 10 * 60 * 1000\n'
  assert.ok(source.includes(limit), `${cli} no longer contains: ${limit}`)
  const script = write('short-limit.mjs', source.replace(limit, 'const TIMEOUT_MS = 200\n'))
  // exec makes sleep the process the time limit kills, so no orphan keeps the output pipe open.
  writeFileSync(join(dir, 'bin', 'npx'), '#!/bin/sh\nexec sleep 5\n')
  const file = write('good.md', CHART)
  const result = run([file], { script })
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /could not run/)
  assert.match(result.stderr, /ETIMEDOUT/)
}))

// Root reads a file whatever its permissions are.
test('an unreadable file is could not run and starts no npx', { skip: process.getuid?.() === 0 && 'root can read it' }, () => withFakeNpx(({ run, calls, write }) => {
  const file = write('locked.md', CHART)
  chmodSync(file, 0o000)
  const result = run([file])
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /EACCES/)
  assert.equal(calls(), null)
}))

test('a file that mentions mermaid but holds no chart is clean', () => withFakeNpx(({ run, calls, write }) => {
  const file = write('prose.md', '# Prose\n\nThis page names mermaid in a sentence and holds no chart.\n')
  const stdout = JSON.stringify({
    version: '0.53.1',
    files: [{ path: file, diagrams: [] }],
    summary: { files: 1, diagrams: 0, ok: 0, errors: 0, warnings: 0 },
  }, null, 2)
  const result = run([file], { stdout })
  assert.equal(result.status, 0, result.stderr)
  assert.equal(result.stdout, 'mermaid-lint: 1 file(s) checked, 0 finding(s)\n')
  assert.deepEqual(calls().slice(6), [file])
}))

test('symlinks are followed once, so a file reached only through one is checked and each real file once', () => withFakeNpx(({ dir, run, calls, write }) => {
  const a = write('loop/a.md', CHART)
  const b = write('loop/b.md', CHART)
  // far.md lies outside the walked folder, so only the symlink leads to it.
  write('outside/far.md', CHART)
  symlinkSync('a.md', join(dir, 'loop', 'alias.md'))
  symlinkSync('.', join(dir, 'loop', 'self'))
  const link = join(dir, 'loop', 'link.md')
  symlinkSync(join('..', 'outside', 'far.md'), link)
  const result = run([join(dir, 'loop')], { stdout: report(a, OK) })
  assert.equal(result.status, 0, result.stderr)
  assert.equal(result.stdout, 'mermaid-lint: 3 file(s) checked, 0 finding(s)\n')
  assert.deepEqual(calls().slice(6), [a, b, link])
}))

test('a PATH without npx is could not run and names npx', () => withFakeNpx(({ dir, run, calls, write }) => {
  const file = write('good.md', CHART)
  const empty = join(dir, 'empty')
  mkdirSync(empty)
  const result = run([file], { path: empty })
  assert.equal(result.status, 2)
  assert.equal(result.stdout, '')
  assert.match(result.stderr, /could not run npx/)
  assert.match(result.stderr, /ENOENT/)
  assert.equal(calls(), null)
}))
