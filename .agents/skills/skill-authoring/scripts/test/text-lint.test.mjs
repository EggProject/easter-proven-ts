import test from 'node:test'
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { lintText } from '../text-lint.mjs'

const cli = fileURLToPath(new URL('../text-lint.mjs', import.meta.url))
const fixtures = fileURLToPath(new URL('./fixtures/text-lint/', import.meta.url))
const run = (...args) => spawnSync(process.execPath, [cli, ...args], { encoding: 'utf8' })
const rules = (text, placeholders = false) => lintText(text, 'sample.md', placeholders).map((f) => f.rule)

test('punctuation rules distinguish prose violations from allowed punctuation', () => {
  assert.deepEqual(rules('a — b'), ['em-dash'])
  assert.deepEqual(rules('a\t–\tb'), ['spaced-en-dash'])
  for (const text of ['a -- b', 'word--word', '--word', 'word--', 'árvíz--tűrő']) {
    assert.deepEqual(rules(text), ['double-hyphen-dash'])
  }
  for (const text of ['plain prose', '1–3', 'a– b', 'a –b', 'hyphen-minus', '---', 'a --- b', '| -- | -- |']) {
    assert.deepEqual(rules(text), [])
  }
  assert.deepEqual(rules('<!-- comment -->'), [])
  assert.deepEqual(rules('<!-- a -- b — -->'), ['double-hyphen-dash', 'em-dash'])
})

test('placeholders are opt-in, including in code', () => {
  assert.deepEqual(rules('{{name}}'), [])
  assert.deepEqual(rules('{{name}}', true), ['placeholder'])
  assert.deepEqual(rules('{{multi\nline}}', true), ['placeholder'])
  assert.deepEqual(rules('{name} {{unfinished', true), ['placeholder'])
  for (const text of ['prose {{unfinished', '`{{unfinished`']) {
    assert.deepEqual(rules(text), [])
    assert.deepEqual(rules(text, true), ['placeholder'])
  }
  assert.deepEqual(rules('{{name}} followed by {{', true), ['placeholder', 'placeholder'])
  const text = '😀 `{{inline}} — – --`\n```\n  {{fenced}} — – --\n```'
  assert.deepEqual(lintText(text, 'sample.md'), [])
  assert.deepEqual(lintText(text, 'sample.md', true).map(({ line, col, rule }) => ({ line, col, rule })), [
    { line: 1, col: 4, rule: 'placeholder' },
    { line: 3, col: 3, rule: 'placeholder' },
  ])
})

test('an expression of GitHub Actions and a field of a Go template are not placeholders', () => {
  for (const text of ['```yaml\nBASE: ${{ github.sha }}\n```', '`docker buildx ls --format {{.Name}}`', '{{ .Release.Name }}', '{{- .Values.x }}', '{{-\n._name}}', '{{.név}}']) {
    assert.deepEqual(rules(text, true), [], text)
  }
  for (const text of ['{{...}}', '{{.}}', '{{. name}}', '{{.5}}', '{{-.Name}}', '{{- name}}']) {
    assert.deepEqual(rules(text, true), ['placeholder'], text)
  }
  assert.deepEqual(rules('${{ github.sha }} {{name}} {{.Name}} {{unfinished', true), ['placeholder', 'placeholder'])
})

test('each placeholder opener is reported at its own position', () => {
  assert.deepEqual(lintText('{{unfinished\n{{name}}', 'sample.md', true).map(({ line, col, rule }) => ({ line, col, rule })), [
    { line: 1, col: 1, rule: 'placeholder' },
    { line: 2, col: 1, rule: 'placeholder' },
  ])
})

test('both fence styles, longer fences, and inline code are ignored', () => {
  assert.deepEqual(lintText(readFileSync(`${fixtures}clean.md`, 'utf8'), 'clean.md'), [])
  for (const fence of ['```', '~~~', '````', '~~~~']) {
    assert.deepEqual(rules(`${fence}\na — b – c -- d {{name}}\n${fence}`), [])
  }
  assert.deepEqual(rules('``a ` — b`` and `--flag`'), [])
  assert.deepEqual(rules('`a\n— b`'), [])
  assert.deepEqual(rules('```\n~~~\n—\n```\nout —'), ['em-dash'])
  assert.deepEqual(rules('````\n```\n—\n````'), [])
  assert.deepEqual(rules('~~~\n—'), [])
  assert.deepEqual(rules('`unclosed —'), ['em-dash'])
  assert.deepEqual(rules('\\`literal —'), ['em-dash'])
})

test('table cells are prose and original Unicode columns survive masking', () => {
  const findings = lintText('`ignored —` 😀 —\r\n| a | b – c |', 'sample.md')
  assert.deepEqual(findings.map(({ file, line, col, rule }) => ({ file, line, col, rule })), [
    { file: 'sample.md', line: 1, col: 15, rule: 'em-dash' },
    { file: 'sample.md', line: 2, col: 9, rule: 'spaced-en-dash' },
  ])
})

test('fences in blockquotes and list items ignore code but retain container prose', () => {
  for (const fence of ['```', '~~~']) {
    for (const [opening, continuation] of [
      ['> ', '> '], ['> > ', '> > '], ['- ', '  '], ['1. ', '   '],
      ['100. ', '     '], ['  - ', '    '], ['- > ', '  > '],
      ['> 1. ', '>    '], ['- - ', '    '],
    ]) {
      const text = `${opening}${fence}\n${continuation}— – -- word {{name}}\n${continuation}${fence}\n${continuation}prose —`
      assert.deepEqual(rules(text), ['em-dash'], text)
      const finding = lintText(text, 'sample.md')[0]
      assert.equal(finding.line, 4)
      assert.equal(finding.col, continuation.length + 7)
    }
    assert.deepEqual(rules(`1. item\n\n   ${fence}\n   —\n   ${fence}\n   prose —`), ['em-dash'])
    assert.deepEqual(rules(`100. item\n     ${fence}\n     —\n     ${fence}\n     prose —`), ['em-dash'])
    assert.deepEqual(rules(`> ${fence}\n> —\noutside —`), ['em-dash'])
    assert.deepEqual(rules(`- ${fence}\n  —\n- prose —`), ['em-dash'])
    assert.deepEqual(rules(`> ${fence}\n> —\n> ${fence[0].repeat(2)}\n> —\n> ${fence}\n> prose —`), ['em-dash'])
  }
  assert.deepEqual(rules('> prose —\n- prose —\n1. prose —\n     prose —'), Array(4).fill('em-dash'))
  assert.deepEqual(rules('    ~~~\n    —\n    ~~~'), ['em-dash'])
})

// A text writes the double hyphen of an address as =- and that of prose as --. The linter reads -- for both and has to report exactly those of prose.
const marked = (text) => {
  const source = text.replaceAll('=-', '--')
  const expected = [...text.matchAll(/--/g)].map(({ index }) => {
    const lines = text.slice(0, index).split('\n')
    return { line: lines.length, col: lines.at(-1).length + 1, rule: 'double-hyphen-dash' }
  })
  return { source, expected }
}
const assertMarked = (texts) => {
  for (const text of texts) {
    const { source, expected } = marked(text)
    assert.deepEqual(lintText(source, 'sample.md').map(({ line, col, rule }) => ({ line, col, rule })), expected, JSON.stringify(source))
  }
}

test('the address of a link is no prose', () => {
  assertMarked([
    '[cli](https://example.org/cli.html#=-option)',
    '![image](one=-two.png "title")',
    '[a](<one two=-three>)',
    '[a]: https://example.org/#one=-two',
    "  [a]: <one=-two> 'title'",
    '> - [a]: one=-two',
    '<https://example.org/#one=-two>',
    '<one=-two@example.org>',
    '# [a](one=-two) #',
    '| [a](one=-two) | <https://example.org/#one=-two> |\n| - | - |',
    '[![image](one=-two)](three=-four)',
    '- [a](one=-two)\r\n\t[b](three=-four)',
  ])
  assert.deepEqual(rules('[a](one—two) [b](<one – two>) <https://example.org/one—two>\n\n[c]: one—two'), [])
  assert.deepEqual(rules('one\r\n[a](two—)'), [])
})

test('the text and the title of a link and the prose beside it stay checked', () => {
  assertMarked([
    '[one -- two](three=-four)',
    '[a](one=-two "three -- four")',
    "[a](<one=-two> 'three--four')",
    '[a](one=-two (three -- four))',
    '[a]: one=-two "three -- four"',
    '[a](one=-two) -- three',
    '[a](one=-two)--three [b](four=-five) six -- seven',
    'one -- [a](two=-three)',
    '<https://example.org/one=-two> -- three',
    '![one -- two](three=-four)',
  ])
  assert.deepEqual(lintText('😀 [a](one--two) 😀 three -- four', 'sample.md').map(({ line, col }) => ({ line, col })), [{ line: 1, col: 25 }])
  assert.deepEqual(rules('[one — two](three "four — five")'), ['em-dash', 'em-dash'])
})

test('a placeholder in an address is reported', () => {
  assert.deepEqual(lintText('[a](one--{{name}}) <https://example.org/one--{{name}}>\n\n[b]: one--{{name}}', 'sample.md', true).map(({ line, col, rule }) => ({ line, col, rule })), [
    { line: 1, col: 10, rule: 'placeholder' },
    { line: 1, col: 46, rule: 'placeholder' },
    { line: 3, col: 11, rule: 'placeholder' },
  ])
})

// CommonMark 0.31.2 (https://spec.commonmark.org/0.31.2/#link-destination) decides these cases; commonmark.js 0.31.2 and micromark 4.0.3 read each of them the same way.
test('an address may stand on a line of its own, but holds no line break', () => {
  assertMarked([
    '[a](\none=-two)',
    '[a](one=-two\n"three -- four")',
    '[a]:\none=-two\n"three -- four"',
    '[a](one--\ntwo)',
    '[a](<one--\ntwo>)',
    '<https://example.org/one--\ntwo>',
    '[a]: one=-\ntwo--three',
  ])
})

test('parentheses in an address are balanced, escaped or between angle brackets', () => {
  assertMarked([
    '[a](one(two(three=-four)))',
    '[a](one(two(three(four=-five))))',
    '[a](one(two(three=-four)))five--six)',
    '[a](one(two(three(four=-five))))six--seven)',
    '[a](one(two(three--four))',
    '[a](one(two(three(four--five)))',
    '[a]: one(two(three--four)',
    '[a](one\\(two=-three)',
    '[a](<one(two=-three>)',
  ])
})

test('text that only looks like a link is prose', () => {
  assertMarked([
    '[a](b -- c)',
    '[a](b--c d)',
    '[a](<b--c>"d")',
    '[a] (b--c)',
    'a](b--c)',
    '\\[a](b--c)',
    '[a [b](c=-d) e](f--g)',
    '[note]: one -- two',
    '[note]: one--two three',
    'text\n[note]: one--two',
    '<https://example.org/one--two three>',
    '<one--two>',
    'https://example.org/one--two',
    '<div>\n[a](b--c)\n</div>',
    '    [a](b--c)',
  ])
})

test('a footnote is prose, although CommonMark reads its first word as an address', () => {
  assertMarked(['[^note]: one--two', '[^note]: [a](one=-two) three--four'])
})

test('CLI follows explicit and discovered symlinks once and terminates cycles', () => {
  const root = mkdtempSync(join(tmpdir(), 'text-lint-links-'))
  try {
    const target = join(root, '.target')
    mkdirSync(target)
    writeFileSync(join(target, 'prose.md'), 'prose —\n')
    writeFileSync(join(target, '.visible.md'), 'prose —\n')
    for (const name of ['.hidden', 'node_modules']) {
      mkdirSync(join(target, name))
      writeFileSync(join(target, name, 'ignored.md'), 'ignored —\n')
    }
    symlinkSync(target, join(root, 'directory'))
    symlinkSync(target, join(root, 'duplicate'))
    symlinkSync(join(target, 'prose.md'), join(root, 'file.md'))
    symlinkSync(root, join(target, 'cycle'))
    symlinkSync(target, join(root, '.hidden-link'))
    symlinkSync(target, join(root, 'node_modules'))
    for (const args of [[join(root, 'directory')], [root], [target], [root, target, join(root, 'file.md')]]) {
      const result = run(...args, '--json')
      assert.equal(result.status, 1, result.stderr)
      const report = JSON.parse(result.stdout)
      assert.equal(report.files_checked, 2)
      assert.equal(report.findings.length, 2)
    }
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test('CLI exits cleanly and prints usage for help', () => {
  const clean = run(`${fixtures}clean.md`)
  assert.equal(clean.status, 0)
  assert.equal(clean.stderr, '')
  assert.equal(clean.stdout, 'text-lint: 1 file(s) checked, 0 finding(s)\n')
  const filled = run(`${fixtures}clean.md`, '--no-placeholders', '--json')
  assert.equal(filled.status, 1)
  assert.deepEqual(JSON.parse(filled.stdout).findings.map(({ line, col, rule }) => ({ line, col, rule })), [
    { line: 4, col: 24, rule: 'placeholder' },
    { line: 5, col: 29, rule: 'placeholder' },
    { line: 8, col: 16, rule: 'placeholder' },
    { line: 12, col: 16, rule: 'placeholder' },
  ])
  const help = run('--help')
  assert.equal(help.status, 0)
  assert.match(help.stdout, /^usage: node scripts\/text-lint\.mjs /)
})

test('CLI emits precise human findings and optional placeholder findings', () => {
  const ordinary = run(`${fixtures}findings.md`)
  assert.equal(ordinary.status, 1)
  assert.match(ordinary.stdout, /findings\.md:1:7 em-dash /)
  assert.match(ordinary.stdout, /findings\.md:8:13 em-dash /)
  assert.doesNotMatch(ordinary.stdout, / placeholder /)
  const filled = run(`${fixtures}findings.md`, '--no-placeholders', '--json')
  assert.equal(filled.status, 1)
  const report = JSON.parse(filled.stdout)
  assert.equal(report.ok, false)
  assert.equal(report.findings.length, 6)
  assert.deepEqual(report.findings.map((f) => f.rule), ['em-dash', 'spaced-en-dash', 'double-hyphen-dash', 'double-hyphen-dash', 'placeholder', 'em-dash'])
})

test('CLI walks recursively, filters extensions, skips excluded folders and deduplicates', () => {
  const defaults = JSON.parse(run(fixtures, '--json').stdout)
  assert.equal(defaults.files_checked, 3)
  assert.equal(defaults.findings.length, 5)
  const extended = run(fixtures, `${fixtures}findings.md`, '--ext', 'md,txt', '--json')
  assert.equal(extended.status, 1)
  const report = JSON.parse(extended.stdout)
  assert.equal(report.files_checked, 4)
  assert.equal(report.findings.length, 6)
  assert.equal(JSON.parse(run(`${fixtures}sample.txt`, '--json').stdout).findings.length, 1)
})

test('CLI returns usage error for invalid arguments and unreadable targets', () => {
  for (const args of [[], ['--unknown'], [fixtures, '--ext'], [fixtures, '--ext', 'md,'], [`${fixtures}missing.md`]]) {
    const result = run(...args)
    assert.equal(result.status, 2)
    assert.match(result.stderr, /usage:/)
    assert.equal(result.stdout, '')
  }
})

test('a walked folder skips test/fixtures, which holds test data, and an explicit one is still checked', () => {
  const root = mkdtempSync(join(tmpdir(), 'text-lint-fixtures-'))
  try {
    mkdirSync(join(root, 'scripts', 'test', 'fixtures'), { recursive: true })
    mkdirSync(join(root, 'fixtures'))
    writeFileSync(join(root, 'doc.md'), 'clean prose\n')
    writeFileSync(join(root, 'fixtures', 'kept.md'), 'clean prose\n')
    writeFileSync(join(root, 'scripts', 'test', 'fixtures', 'bad.md'), 'a \u2014 b\n')
    const walked = run(root, '--json')
    assert.equal(walked.status, 0, walked.stdout)
    assert.equal(JSON.parse(walked.stdout).files_checked, 2)
    const explicit = run(join(root, 'scripts', 'test', 'fixtures'), '--json')
    assert.equal(explicit.status, 1)
    assert.equal(JSON.parse(explicit.stdout).findings[0].rule, 'em-dash')
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test('help names every long option and environment variable the script reads', () => {
  const help = run('--help').stdout
  const source = readFileSync(cli, 'utf8')
  const mainSrc = source.slice(source.indexOf('export function main('))
  const options = new Set([...mainSrc.matchAll(/'(--[a-z][a-z-]*)'/g)].map((m) => m[1]))
  const envVars = new Set([...source.matchAll(/process\.env\.([A-Z0-9_]+)/g)].map((m) => m[1]))
  assert.ok(options.size >= 4)
  for (const option of options) assert.ok(help.includes(option), option)
  for (const envVar of envVars) assert.ok(help.includes(envVar), envVar)
})

test('CLI runs when invoked through a symlink to its folder', () => {
  const root = mkdtempSync(join(tmpdir(), 'text-lint-symlink-'))
  try {
    const target = join(root, 'em-dash.md')
    writeFileSync(target, 'a \u2014 b\n')
    const linkDir = join(root, 'scripts-link')
    symlinkSync(dirname(cli), linkDir)
    const real = run(target)
    const linked = spawnSync(process.execPath, [join(linkDir, 'text-lint.mjs'), target], { encoding: 'utf8' })
    assert.equal(linked.status, 1)
    assert.match(linked.stdout, /em-dash/)
    assert.equal(linked.status, real.status)
    assert.equal(linked.stdout, real.stdout)
    assert.equal(linked.stderr, real.stderr)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
