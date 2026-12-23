import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { lintPage } from '../wiki-text-lint.mjs'

const script = fileURLToPath(new URL('../wiki-text-lint.mjs', import.meta.url))
const SOURCE = '[source](https://github.com/owner/repository/blob/main/file.go)'
const rules = text => lintPage('Page.md', `${text}\n\n${SOURCE}\n`).map(finding => finding.rule)

const FAULTS = [
  ['filler', 'You can simply run it.'],
  ['filler', 'It is worth noting the limit.'],
  ['filler', 'Moreover, it runs.'],
  ['inflated', 'A powerful prover.'],
  ['inflated', 'The type serves as a contract.'],
  ['inflated', 'This showcases the proof.'],
  ['vague', 'It supports various types.'],
  ['vague', 'Numbers, strings, etc.'],
  ['contrast', 'It checks not only types but also values.'],
  ['contrast', "It's not a linter, it's a prover."],
  ['exclamation', 'The build passes!'],
  ['em-dash', 'A proof \u2014 not a test.'],
]
for (const [rule, text] of FAULTS) {
  test(`${rule}: ${text}`, () => assert.deepEqual(rules(text), [rule]))
}

test('plain facts are clean', () => {
  assert.deepEqual(rules('The build fails with `CP100`. The message shows a counterexample.'), [])
})

test('code, link targets and comments are not prose', () => {
  assert.deepEqual(rules('```ts\nconst easy = !ready; // simply\n```'), [])
  assert.deepEqual(rules('````md\n```\nsimply\n```\n````'), [])
  assert.deepEqual(rules('The field `very` and ``a ` just``.'), [])
  assert.deepEqual(rules('[page](https://example.com/very/easy)'), [])
  assert.deepEqual(rules('<!-- just a comment -->'), [])
})

test('text after a code block is read again, at its line and column', () => {
  const [finding] = lintPage('Page.md', `${SOURCE}\n\`\`\`ts\nvery\n\`\`\`\nIt is very slow.\n`)
  assert.deepEqual(finding, { column: 7, line: 5, rule: 'filler', text: 'very' })
})

test('a page needs a link to a file of the repository, the sidebar and the footer do not', () => {
  assert.deepEqual(lintPage('Page.md', 'A fact.\n').map(finding => finding.rule), ['no-source'])
  assert.deepEqual(lintPage('_Sidebar.md', 'A fact.\n'), [])
})

test('the exit status: 0 clean, 1 findings, 2 usage or read error', () => {
  const folder = mkdtempSync(join(tmpdir(), 'easter-proven-ts-wiki-text-lint-'))
  const run = (...targets) => spawnSync(process.execPath, [script, ...targets], { encoding: 'utf8' })
  try {
    assert.equal(run(folder).status, 2)
    writeFileSync(join(folder, 'Page.md'), `A fact. ${SOURCE}\n`)
    assert.equal(run(folder).status, 0)
    writeFileSync(join(folder, 'Page.md'), `A very big fact. ${SOURCE}\n`)
    const failed = run(folder)
    assert.equal(failed.status, 1)
    assert.match(failed.stdout, /Page\.md:1:3 filler: very\n1 pages, 1 findings/u)
    assert.equal(run().status, 2)
    assert.equal(run(join(folder, 'missing')).status, 2)
  } finally {
    rmSync(folder, { force: true, recursive: true })
  }
})
