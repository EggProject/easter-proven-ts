import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import test, { after } from 'node:test'
import { INSTRUCTION_FILE_NAME, descriptionValue, extractReferences, linkTargets, lintSkill, readMarkdown, skillBody } from '../skill-lint.mjs'
import { lintText } from '../text-lint.mjs'

const fixtures = fileURLToPath(new URL('./fixtures/skill-lint/', import.meta.url))
const cli = fileURLToPath(new URL('../skill-lint.mjs', import.meta.url))
// A fixture keeps its SKILL.md as SKILL.fixture.md, because this folder lies inside a
// skill and Codex registers every nested SKILL.md as a skill of its own (openai/codex
// issue 22275). Each fixture is linted from a temporary copy under its real name, inside
// a temporary workspace that holds the workspace scripts the fixtures name.
const WORKSPACE_FILES = ['.agents/scripts/fixture-tool.sh', '.agents/skills/other/scripts/x.mjs', '.claude/hooks/x.mjs', '.agents/my scripts/spaced.sh', '.agents/scripts/fixture-no-ext', '.agents/scripts/sub/tool', '.agents/skills/other/scripts/tool']
const copies = new Map()
const materialize = (name) => {
  if (!copies.has(name)) {
    const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-fixture-'))
    for (const file of WORKSPACE_FILES) {
      mkdirSync(join(workspace, file, '..'), { recursive: true })
      writeFileSync(join(workspace, file), '')
    }
    const dir = join(workspace, '.agents', 'skills', name)
    cpSync(join(fixtures, name), dir, { recursive: true })
    renameSync(join(dir, 'SKILL.fixture.md'), join(dir, 'SKILL.md'))
    copies.set(name, { workspace, dir })
  }
  return copies.get(name).dir
}
after(() => {
  for (const { workspace } of copies.values()) rmSync(workspace, { recursive: true, force: true })
})
const findings = (name) => lintSkill(materialize(name))

for (const name of ['plain-colon', 'plain-hash', 'plain-indicators']) {
  test(`frontmatter-plain-scalar flags ${name}`, () => {
    const actual = findings(name)
    const count = name === 'plain-indicators' ? 13 : 1
    assert.equal(actual.length, count)
    for (const finding of actual) {
      assert.equal(finding.rule, 'frontmatter-plain-scalar')
      assert.equal(finding.file, 'SKILL.md')
      assert.equal(finding.skill, materialize(name))
      assert.match(finding.message, /line \d+/)
    }
  })
}

test('frontmatter-plain-scalar handles conditional indicators', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-conditional-'))
  try {
    for (const [fixture, lines] of [
      ['conditional-invalid.txt', [3, 4, 5, 6, 7, 8, 9, 10, 11]],
      ['conditional-valid.txt', []],
    ]) {
      writeFileSync(join(dir, 'SKILL.md'), readFileSync(join(fixtures, fixture)))
      const actual = lintSkill(dir)
      assert.deepEqual(actual.map((finding) => finding.rule), lines.map(() => 'frontmatter-plain-scalar'))
      assert.deepEqual(actual.map((finding) => Number(finding.message.match(/line (\d+)/)[1])), lines)
    }
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

for (const name of ['double-quoted', 'single-quoted', 'folded-block', 'literal-block', 'clean', 'no-frontmatter']) {
  test(`frontmatter-plain-scalar accepts ${name}`, () => {
    assert.deepEqual(findings(name), [])
  })
}

for (const [rule, fixture, file] of [
  ['skill-md-too-long', 'long-body', 'SKILL.md'],
  ['reference-missing-toc', 'missing-toc', 'references/guide.md'],
  ['nested-reference', 'nested-reference', 'detail.txt'],
  ['missing-reference', 'missing-reference', 'SKILL.md'],
  ['unlinked-helper', 'backtick-helper', 'scripts/run.sh'],
  ['unlinked-helper', 'unmentioned-helper', 'scripts/run.sh'],
  ['description-too-long', 'long-description', 'SKILL.md'],
]) {
  test(`${rule} fires on its minimal fixture and stays quiet on a clean skill`, () => {
    const actual = findings(fixture)
    assert.equal(actual.length, 1)
    assert.equal(actual[0].rule, rule)
    assert.equal(actual[0].file, file)
    assert.deepEqual(findings('clean'), [])
  })
}

const ARGUMENT_RULES = new Set(['non-portable-argument-key', 'argument-in-shell-line', 'unescaped-dollar-digit'])
const argumentRows = (name) => findings(name)
  .filter((f) => ARGUMENT_RULES.has(f.rule))
  .map((f) => [f.rule, f.file, Number(f.message.match(/^line (\d+):/)[1])])

for (const [fixture, expected] of [
  // An argument in an inline !`...` at line start or after white space, or in a ```! block;
  // \\$0 is not escaped, \$ARGUMENTS is, and KEY=!`...` is no shell line.
  ['argument-shell-line', [
    ['non-portable-argument-key', 'SKILL.md', 4],
    ['argument-in-shell-line', 'SKILL.md', 10],
    ['argument-in-shell-line', 'SKILL.md', 11],
    ['argument-in-shell-line', 'SKILL.md', 12],
    ['argument-in-shell-line', 'SKILL.md', 13],
    ['argument-in-shell-line', 'SKILL.md', 18],
    ['unescaped-dollar-digit', 'SKILL.md', 13],
  ]],
  // $ARGUMENTS in the body makes the skill take arguments: $5, \\$2 and $0 in a code block
  // are flagged, \$1.00 is not.
  ['dollar-digit', [
    ['unescaped-dollar-digit', 'SKILL.md', 9],
    ['unescaped-dollar-digit', 'SKILL.md', 11],
    ['unescaped-dollar-digit', 'SKILL.md', 14],
  ]],
  // With no argument key and only an escaped \$ARGUMENTS, the skill takes no arguments.
  ['dollar-digit-no-arguments', []],
  // Claude Code substitutes arguments only in the body, so the $5 in the description stays quiet.
  ['dollar-digit-frontmatter', [['unescaped-dollar-digit', 'SKILL.md', 9]]],
  // The arguments key declares names as a space-separated string or a block list, and is not portable.
  ['arguments-string', [
    ['non-portable-argument-key', 'SKILL.md', 4],
    ['argument-in-shell-line', 'SKILL.md', 8],
    ['argument-in-shell-line', 'SKILL.md', 9],
  ]],
  ['arguments-block-list', [
    ['non-portable-argument-key', 'SKILL.md', 4],
    ['argument-in-shell-line', 'SKILL.md', 10],
    ['argument-in-shell-line', 'SKILL.md', 11],
  ]],
  // A blank line, a comment line or a trailing comment does not end the block list.
  ['arguments-block-list-gaps', [
    ['non-portable-argument-key', 'SKILL.md', 4],
    ['argument-in-shell-line', 'SKILL.md', 12],
  ]],
  // A flow list may continue on the next line.
  ['arguments-flow-multiline', [
    ['non-portable-argument-key', 'SKILL.md', 4],
    ['argument-in-shell-line', 'SKILL.md', 9],
  ]],
  // A quoted key is the same key.
  ['argument-hint-quoted', [
    ['non-portable-argument-key', 'SKILL.md', 4],
    ['non-portable-argument-key', 'SKILL.md', 6],
    ['unescaped-dollar-digit', 'SKILL.md', 10],
  ]],
  // The arguments key alone makes a skill take arguments, and declares $plan.
  ['dollar-digit-arguments-key', [
    ['non-portable-argument-key', 'SKILL.md', 4],
    ['argument-in-shell-line', 'SKILL.md', 10],
    ['unescaped-dollar-digit', 'SKILL.md', 9],
  ]],
  // metadata.argument-hint alone makes the skill take arguments, so $1 is flagged too.
  ['argument-hint-nested-dollar-digit', [
    ['non-portable-argument-key', 'SKILL.md', 5],
    ['unescaped-dollar-digit', 'SKILL.md', 10],
  ]],
  ['argument-hint-top-level', [['non-portable-argument-key', 'SKILL.md', 4]]],
  // A blank line inside metadata: does not end the map.
  ['argument-hint-nested', [['non-portable-argument-key', 'SKILL.md', 7]]],
  // Only a direct child of metadata: is a metadata key.
  ['argument-hint-deep', []],
  ['arguments-clean', []],
  ['clean', []],
]) {
  test(`argument rules report the expected lines on ${fixture}`, () => {
    assert.deepEqual(argumentRows(fixture), expected)
  })
}

test('a skill that takes $ARGUMENTS with no argument key has no finding at all', () => {
  assert.deepEqual(findings('arguments-clean'), [])
})

test('non-portable-argument-key gives the reason and asks for the command form in the body', () => {
  const commandForm = /drop it.* write the command form \(for example \/skill-name <command> \[options\]\) in the body next to \$ARGUMENTS$/
  const top = findings('argument-hint-top-level')[0].message
  assert.match(top, /top-level argument-hint key is outside the six spec fields, so claude\.ai upload and the Skills API fail/)
  assert.match(top, commandForm)
  const nested = findings('argument-hint-nested')[0].message
  assert.match(nested, /argument-hint under metadata: reuses a front matter field name/)
  assert.match(nested, commandForm)
  const args = findings('arguments-string')[0].message
  assert.match(args, /top-level arguments key is outside the six spec fields/)
  assert.match(args, commandForm)
})

test('outside-script-reference flags a script path that leaves the skill and accepts one inside it, a site path, a placeholder path or an example block', () => {
  const rows = (name) => findings(name).map((f) => [f.rule, f.file, f.message.match(/line (\d+)/)[1]])
  assert.deepEqual(rows('outside-script'), [
    ['outside-script-reference', 'SKILL.md', '3'],
    ['outside-script-reference', 'SKILL.md', '8'],
    ['outside-script-reference', 'SKILL.md', '9'],
    ['outside-script-reference', 'SKILL.md', '10'],
    ['outside-script-reference', 'SKILL.md', '11'],
    ['outside-script-reference', 'SKILL.md', '13'],
    ['outside-script-reference', 'SKILL.md', '14'],
    ['outside-script-reference', 'SKILL.md', '16'],
    ['outside-script-reference', 'SKILL.md', '17'],
    ['outside-script-reference', 'SKILL.md', '24'],
    ['outside-script-reference', 'SKILL.md', '28'],
    ['outside-script-reference', 'SKILL.md', '32'],
    ['outside-script-reference', 'SKILL.md', '44'],
    ['outside-script-reference', 'SKILL.md', '46'],
    ['outside-script-reference', 'SKILL.md', '46'],
    ['outside-script-reference', 'SKILL.md', '48'],
    ['outside-script-reference', 'SKILL.md', '48'],
    ['outside-script-reference', 'SKILL.md', '54'],
    ['outside-script-reference', 'SKILL.md', '66'],
    ['outside-script-reference', 'SKILL.md', '66'],
    ['outside-script-reference', 'SKILL.md', '66'],
    ['outside-script-reference', 'SKILL.md', '67'],
    ['outside-script-reference', 'SKILL.md', '67'],
    ['outside-script-reference', 'SKILL.md', '67'],
    ['outside-script-reference', 'SKILL.md', '67'],
    ['outside-script-reference', 'SKILL.md', '69'],
    ['outside-script-reference', 'SKILL.md', '69'],
    ['outside-script-reference', 'SKILL.md', '69'],
    ['outside-script-reference', 'SKILL.md', '70'],
    ['outside-script-reference', 'SKILL.md', '71'],
    ['outside-script-reference', 'SKILL.md', '72'],
    ['outside-script-reference', 'SKILL.md', '82'],
    ['outside-script-reference', 'SKILL.md', '86'],
    ['outside-script-reference', 'SKILL.md', '88'],
    ['outside-script-reference', 'SKILL.md', '90'],
    ['outside-script-reference', 'SKILL.md', '92'],
    ['outside-script-reference', 'SKILL.md', '92'],
    ['outside-script-reference', 'SKILL.md', '93'],
    ['outside-script-reference', 'SKILL.md', '119'],
    ['outside-script-reference', 'SKILL.md', '119'],
    ['outside-script-reference', 'SKILL.md', '123'],
    ['outside-script-reference', 'SKILL.md', '125'],
    ['outside-script-reference', 'SKILL.md', '142'],
    ['outside-script-reference', 'SKILL.md', '156'],
    ['outside-script-reference', 'SKILL.md', '158'],
    ['outside-script-reference', 'SKILL.md', '160'],
    ['outside-script-reference', 'SKILL.md', '162'],
    ['outside-script-reference', 'SKILL.md', '164'],
    ['outside-script-reference', 'SKILL.md', '166'],
    ['outside-script-reference', 'SKILL.md', '172'],
    ['outside-script-reference', 'SKILL.md', '176'],
    ['outside-script-reference', 'SKILL.md', '180'],
    ['outside-script-reference', 'SKILL.md', '184'],
    ['outside-script-reference', 'SKILL.md', '186'],
    ['outside-script-reference', 'SKILL.md', '188'],
    ['outside-script-reference', 'SKILL.md', '190'],
    ['outside-script-reference', 'SKILL.md', '192'],
    ['outside-script-reference', 'SKILL.md', '194'],
    ['outside-script-reference', 'SKILL.md', '196'],
    ['outside-script-reference', 'SKILL.md', '198'],
    ['outside-script-reference', 'SKILL.md', '201'],
    ['outside-script-reference', 'SKILL.md', '203'],
    ['outside-script-reference', 'SKILL.md', '213'],
    ['outside-script-reference', 'SKILL.md', '219'],
    ['outside-script-reference', 'SKILL.md', '221'],
    ['outside-script-reference', 'SKILL.md', '223'],
    ['outside-script-reference', 'SKILL.md', '225'],
    ['outside-script-reference', 'SKILL.md', '227'],
    ['outside-script-reference', 'SKILL.md', '229'],
    ['outside-script-reference', 'SKILL.md', '231'],
    ['outside-script-reference', 'SKILL.md', '239'],
    ['outside-script-reference', 'SKILL.md', '239'],
    ['outside-script-reference', 'SKILL.md', '243'],
    ['outside-script-reference', 'SKILL.md', '245'],
    ['outside-script-reference', 'SKILL.md', '252'],
    ['outside-script-reference', 'SKILL.md', '253'],
    ['outside-script-reference', 'SKILL.md', '262'],
    ['outside-script-reference', 'SKILL.md', '265'],
    ['outside-script-reference', 'SKILL.md', '269'],
    ['outside-script-reference', 'SKILL.md', '272'],
    ['outside-script-reference', 'SKILL.md', '273'],
    ['outside-script-reference', 'SKILL.md', '273'],
    ['outside-script-reference', 'SKILL.md', '274'],
    ['outside-script-reference', 'SKILL.md', '274'],
    ['outside-script-reference', 'SKILL.md', '275'],
    ['outside-script-reference', 'SKILL.md', '275'],
    ['outside-script-reference', 'SKILL.md', '279'],
    ['outside-script-reference', 'SKILL.md', '281'],
    ['outside-script-reference', 'SKILL.md', '281'],
    ['outside-script-reference', 'SKILL.md', '281'],
    ['outside-script-reference', 'SKILL.md', '281'],
    ['outside-script-reference', 'SKILL.md', '283'],
    ['outside-script-reference', 'SKILL.md', '283'],
    ['outside-script-reference', 'SKILL.md', '285'],
    ['outside-script-reference', 'SKILL.md', '287'],
    ['outside-script-reference', 'SKILL.md', '287'],
    ['outside-script-reference', 'SKILL.md', '289'],
    ['outside-script-reference', 'SKILL.md', '291'],
    ['outside-script-reference', 'SKILL.md', '291'],
    ['outside-script-reference', 'SKILL.md', '293'],
    ['outside-script-reference', 'SKILL.md', '293'],
    ['outside-script-reference', 'SKILL.md', '295'],
    ['outside-script-reference', 'SKILL.md', '297'],
    ['outside-script-reference', 'SKILL.md', '297'],
    ['outside-script-reference', 'SKILL.md', '297'],
    ['outside-script-reference', 'SKILL.md', '299'],
    ['outside-script-reference', 'SKILL.md', '299'],
    ['outside-script-reference', 'SKILL.md', '301'],
    ['outside-script-reference', 'SKILL.md', '301'],
    ['outside-script-reference', 'SKILL.md', '301'],
    ['outside-script-reference', 'SKILL.md', '303'],
    ['outside-script-reference', 'SKILL.md', '305'],
    ['outside-script-reference', 'SKILL.md', '307'],
    ['outside-script-reference', 'SKILL.md', '317'],
    ['outside-script-reference', 'SKILL.md', '320'],
    ['outside-script-reference', 'SKILL.md', '325'],
    ['outside-script-reference', 'SKILL.md', '332'],
    ['outside-script-reference', 'SKILL.md', '338'],
    ['outside-script-reference', 'SKILL.md', '340'],
    ['outside-script-reference', 'SKILL.md', '341'],
    ['outside-script-reference', 'SKILL.md', '342'],
    ['outside-script-reference', 'SKILL.md', '343'],
    ['outside-script-reference', 'SKILL.md', '345'],
    ['outside-script-reference', 'SKILL.md', '346'],
    ['outside-script-reference', 'SKILL.md', '347'],
    ['outside-script-reference', 'SKILL.md', '349'],
    ['outside-script-reference', 'SKILL.md', '350'],
    ['outside-script-reference', 'SKILL.md', '351'],
    ['outside-script-reference', 'SKILL.md', '352'],
    ['outside-script-reference', 'SKILL.md', '353'],
    ['outside-script-reference', 'SKILL.md', '354'],
    ['outside-script-reference', 'SKILL.md', '355'],
    ['outside-script-reference', 'SKILL.md', '356'],
    ['outside-script-reference', 'SKILL.md', '357'],
    ['outside-script-reference', 'SKILL.md', '358'],
    ['outside-script-reference', 'SKILL.md', '359'],
    ['outside-script-reference', 'SKILL.md', '360'],
    ['outside-script-reference', 'SKILL.md', '361'],
    ['outside-script-reference', 'SKILL.md', '362'],
    ['outside-script-reference', 'SKILL.md', '363'],
    ['outside-script-reference', 'SKILL.md', '364'],
    ['outside-script-reference', 'SKILL.md', '365'],
    ['outside-script-reference', 'SKILL.md', '366'],
    ['outside-script-reference', 'SKILL.md', '367'],
    ['outside-script-reference', 'SKILL.md', '368'],
    ['outside-script-reference', 'SKILL.md', '369'],
    ['outside-script-reference', 'SKILL.md', '370'],
    ['outside-script-reference', 'SKILL.md', '371'],
    ['outside-script-reference', 'SKILL.md', '372'],
    ['outside-script-reference', 'SKILL.md', '373'],
    ['outside-script-reference', 'SKILL.md', '374'],
    ['outside-script-reference', 'SKILL.md', '375'],
    ['outside-script-reference', 'SKILL.md', '376'],
    ['outside-script-reference', 'SKILL.md', '377'],
    ['outside-script-reference', 'SKILL.md', '378'],
    ['outside-script-reference', 'SKILL.md', '379'],
    ['outside-script-reference', 'SKILL.md', '380'],
    ['outside-script-reference', 'SKILL.md', '381'],
    ['outside-script-reference', 'SKILL.md', '382'],
    ['outside-script-reference', 'SKILL.md', '383'],
    ['outside-script-reference', 'SKILL.md', '384'],
    ['outside-script-reference', 'SKILL.md', '385'],
    ['outside-script-reference', 'SKILL.md', '386'],
    ['outside-script-reference', 'SKILL.md', '387'],
    ['outside-script-reference', 'SKILL.md', '388'],
    ['outside-script-reference', 'SKILL.md', '389'],
    ['outside-script-reference', 'SKILL.md', '390'],
    ['outside-script-reference', 'SKILL.md', '391'],
    ['outside-script-reference', 'SKILL.md', '392'],
    ['outside-script-reference', 'SKILL.md', '393'],
    ['outside-script-reference', 'SKILL.md', '394'],
    ['outside-script-reference', 'SKILL.md', '395'],
    ['outside-script-reference', 'SKILL.md', '396'],
    ['outside-script-reference', 'SKILL.md', '397'],
    ['outside-script-reference', 'SKILL.md', '398'],
    ['outside-script-reference', 'SKILL.md', '399'],
    ['outside-script-reference', 'SKILL.md', '411'],
    ['outside-script-reference', 'SKILL.md', '412'],
    ['outside-script-reference', 'SKILL.md', '413'],
    ['outside-script-reference', 'SKILL.md', '414'],
    ['outside-script-reference', 'SKILL.md', '415'],
    ['outside-script-reference', 'SKILL.md', '416'],
    ['outside-script-reference', 'SKILL.md', '417'],
    ['outside-script-reference', 'SKILL.md', '418'],
    ['outside-script-reference', 'SKILL.md', '419'],
    ['outside-script-reference', 'SKILL.md', '419'],
    ['outside-script-reference', 'SKILL.md', '422'],
    ['outside-script-reference', 'SKILL.md', '457'],
    ['outside-script-reference', 'SKILL.md', '458'],
    ['outside-script-reference', 'SKILL.md', '459'],
    ['outside-script-reference', 'SKILL.md', '468'],
    ['outside-script-reference', 'SKILL.md', '471'],
    ['outside-script-reference', 'SKILL.md', '472'],
    ['outside-script-reference', 'SKILL.md', '473'],
    ['outside-script-reference', 'SKILL.md', '474'],
    ['outside-script-reference', 'SKILL.md', '475'],
    ['outside-script-reference', 'SKILL.md', '487'],
    ['outside-script-reference', 'SKILL.md', '489'],
    ['outside-script-reference', 'SKILL.md', '489'],
    ['outside-script-reference', 'SKILL.md', '489'],
    ['outside-script-reference', 'SKILL.md', '499'],
    ['outside-script-reference', 'SKILL.md', '499'],
    ['outside-script-reference', 'SKILL.md', '499'],
    ['outside-script-reference', 'SKILL.md', '502'],
    ['outside-script-reference', 'SKILL.md', '503'],
    ['outside-script-reference', 'references/extra.md', '1'],
    ['outside-script-reference', 'references/extra.md', '44'],
    ['outside-script-reference', 'references/extra.md', '45'],
    ['outside-script-reference', 'references/extra.md', '45'],
    ['outside-script-reference', 'references/extra.md', '45'],
    ['outside-script-reference', 'references/extra.md', '46'],
    ['outside-script-reference', 'references/extra.md', '46'],
    ['outside-script-reference', 'references/extra.md', '46'],
    ['outside-script-reference', 'references/extra.md', '48'],
    ['outside-script-reference', 'references/extra.md', '49'],
    ['outside-script-reference', 'references/extra.md', '52'],
    ['outside-script-reference', 'scripts/run.sh', '2'],
  ])
  // The path is named as the line holds it: a non-ASCII letter belongs to it, and a
  // single ~ that strikes text through is no home path.
  const names = JSON.parse(readFileSync(join(fixtures, 'outside-script-named.json'), 'utf8'))
  for (const [key, expected] of Object.entries(names)) {
    const [file, line] = key.includes(':') ? key.split(':') : ['SKILL.md', key]
    const named = findings('outside-script')
      .filter((f) => f.file === file && f.message.startsWith(`line ${line} `))
      .map((f) => f.message.split(' names ')[1].split(', a script')[0])
    assert.deepEqual(named, expected, key)
  }
  assert.deepEqual(findings('clean'), [])
})

// A literal outside path in this file would itself be a finding, so it is spelled in parts.
const outsidePath = (name) => ['', 'opt', 'tools', name].join('/')

test('SKILL.md front matter is YAML text, never a Markdown block', () => {
  const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-frontmatter-'))
  try {
    const dir = join(workspace, '.agents', 'skills', 'frontmatter')
    mkdirSync(join(dir, 'references'), { recursive: true })
    // A block scalar's indented line names a script in YAML, so it is no Markdown example.
    writeFileSync(join(dir, 'SKILL.md'), `---\nname: frontmatter\ndescription: |\n\n    ${outsidePath('fm-indented.sh')}\n---\n[Guide](references/x.md)\n`)
    // The same block at the start of a reference file is plain Markdown: there the
    // indented line is an indented code example, which names no script.
    writeFileSync(join(dir, 'references', 'x.md'), `---\nname: frontmatter\ndescription: |\n\n    ${outsidePath('ref-indented.sh')}\n---\n`)
    assert.deepEqual(lintSkill(dir).map((f) => [f.rule, f.file, f.message.split(', a script')[0]]), [
      ['outside-script-reference', 'SKILL.md', `line 5 names ${outsidePath('fm-indented.sh')}`],
    ])
  } finally {
    rmSync(workspace, { recursive: true, force: true })
  }
})

test('a tag in SKILL.md front matter does not carry into the body', () => {
  const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-frontmatter-tag-'))
  try {
    const dir = join(workspace, '.agents', 'skills', 'frontmatter-tag')
    mkdirSync(dir, { recursive: true })
    writeFileSync(join(dir, 'SKILL.md'), `---\nname: frontmatter-tag\ndescription: <img\n---\nsrc="${outsidePath('after-frontmatter.sh')}"\n`)
    assert.deepEqual(lintSkill(dir).map((f) => [f.rule, f.file, f.message.split(', a script')[0]]), [
      ['outside-script-reference', 'SKILL.md', `line 5 names ${outsidePath('after-frontmatter.sh')}`],
    ])
  } finally {
    rmSync(workspace, { recursive: true, force: true })
  }
})

test('a SKILL.md without a closing --- has no front matter, so its indented line is an example', () => {
  const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-open-frontmatter-'))
  try {
    const dir = join(workspace, '.agents', 'skills', 'open-frontmatter')
    mkdirSync(dir, { recursive: true })
    // The whole file is Markdown, so the indented line is an indented code block. Were it
    // front matter, the raw-line scan would report the path.
    writeFileSync(join(dir, 'SKILL.md'), `---\nname: open-frontmatter\ndescription: |\n\n    ${outsidePath('no-close.sh')}\n`)
    assert.deepEqual(lintSkill(dir), [])
  } finally {
    rmSync(workspace, { recursive: true, force: true })
  }
})

test('a * in SKILL.md front matter is text, not emphasis, so a path right after it is a pattern', () => {
  const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-frontmatter-emphasis-'))
  try {
    const dir = join(workspace, '.agents', 'skills', 'frontmatter-emphasis')
    mkdirSync(dir, { recursive: true })
    writeFileSync(join(dir, 'SKILL.md'), `---\nname: frontmatter-emphasis\ndescription: **${outsidePath('em.sh')}**\n---\n# X\n\nNothing here.\n`)
    // The plain scalar rule proves the block is read as front matter; the path itself
    // names nothing, because the * before it is text that makes it a pattern.
    assert.deepEqual(lintSkill(dir).map((f) => f.rule), ['frontmatter-plain-scalar'])
  } finally {
    rmSync(workspace, { recursive: true, force: true })
  }
})

test('empty front matter without a blank line is recognized in body length and plain scalar checks', () => {
  const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-empty-fm-'))
  try {
    const dir = join(workspace, '.agents', 'skills', 'empty-fm')
    mkdirSync(dir, { recursive: true })
    assert.equal(skillBody('---\n---\n# Hi\n'), '# Hi\n')
    writeFileSync(join(dir, 'SKILL.md'), `---\n---\n${'line\n'.repeat(500)}`)
    assert.deepEqual(lintSkill(dir), [])
  } finally {
    rmSync(workspace, { recursive: true, force: true })
  }
})

test('SKILL.md front matter keeps escaped quotes inside single- and double-quoted YAML scalars', () => {
  const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-fm-escapes-'))
  try {
    const dir = join(workspace, '.agents', 'skills', 'fm-escapes')
    mkdirSync(dir, { recursive: true })
    const sqPath = ['', 'opt', "my''s fm", 'sq2.sh'].join('/')
    const dqPath = ['', 'opt', 'my fm', 'dq.sh'].join('/')
    writeFileSync(join(dir, 'SKILL.md'), `---\nname: fm-escapes\ndescription: '${sqPath}'\nnote: "It is 5\\" ${dqPath}"\n---\n# H\n`)
    assert.deepEqual(lintSkill(dir).map((f) => [f.rule, f.message.split(' names ')[1].split(', a script')[0]]), [
      ['outside-script-reference', sqPath],
      ['outside-script-reference', dqPath],
    ])
  } finally {
    rmSync(workspace, { recursive: true, force: true })
  }
})

test('descriptionValue reads the description as YAML folds it', () => {
  // Each expected value is what the yaml package (2.9.1) parses from the same front matter.
  for (const [frontmatter, expected] of [
    ['description: Plain text # comment', 'Plain text'],
    ['description: a#b c', 'a#b c'],
    ['description:\n  React patterns\n  that scale.\n\n  New para.\nname: x', 'React patterns that scale.\nNew para.'],
    ['description: First\n  second # comment\nname: x', 'First second'],
    ["description: 'It''s\n  folded'", "It's folded"],
    ['description: "Tab\\tand \\u00e9\\x41 \\\n  joined"', 'Tab\tand éA joined'],
    ['description: "a  \n\n  b"', 'a\nb'],
    ['description: "x" # c', 'x'],
    ['description: >-\n  one\n  two\n\n  three\n    more\n  four\nname: x', 'one two\nthree\n  more\nfour'],
    ['description: |\n  one\n  two\n\nname: x', 'one\ntwo\n'],
    ['description: >+\n  one\n\nname: x', 'one\n\n'],
    ['description: >2-\n    indented\n  next', '  indented\nnext'],
    ['description: >- # comment\n  text', 'text'],
    ['description: # c\n  |', ''],
    ['description:\n  >-\n  text\n  more', 'text more'],
    ['description: "a  "', 'a  '],
    ["description: 'a  '", 'a  '],
    ['description: "bad \\uZZZZ"', 'bad \\uZZZZ'],
    ['description: "\\UFFFFFFFF"', '\\UFFFFFFFF'],
    ['description: "a \\x4 b"', 'a \\x4 b'],
    ['description: "\\U0001D538 ok"', '𝔸 ok'],
    ['description: # comment\n  text', 'text'],
    ['description:\n  # comment\n  text\n  more', 'text more'],
    ['description: # c\n\n  # d\n  text', 'text'],
    ['description:\n# c\n  text', 'text'],
    ['description:\n# c\n# d\n  text\n  more\nname: x', 'text more'],
    ['description:\n# c\nname: x', ''],
    ['description: |\n  one\n     \n  two', 'one\n   \ntwo\n'],
    ['description: >\n  one\n     \n  two', 'one\n   \ntwo\n'],
    ['description: |-\n  one\n     ', 'one\n   '],
    ['description: >-\n  one\n   \n\n  two', 'one\n \n\ntwo'],
    ['description: |\n    \n  ', ''],
    ['description: \u00a0no-break \u3000ideographic', '\u00a0no-break \u3000ideographic'],
    ['description: |\n  \u00a0\n    b', '\u00a0\n  b\n'],
    ['name: x', ''],
  ]) {
    assert.equal(descriptionValue(`---\n${frontmatter}\n---\n# H\n`), expected, frontmatter)
  }
})

test('descriptionValue keeps an escape that names no Unicode character as written, and lintSkill goes on', () => {
  // A YAML escape stands for a Unicode character, and a surrogate is none (yaml 2.9.1 decodes it to a lone surrogate).
  assert.equal(descriptionValue('---\ndescription: "\\uD800x"\n---\n# H\n'), '\\uD800x')
  // yaml 2.9.1 reports an escape it does not know (BAD_DQ_ESCAPE) and keeps it as written.
  assert.equal(descriptionValue('---\ndescription: "a\\qb"\n---\n# H\n'), 'a\\qb')
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-escape-'))
  try {
    writeFileSync(join(dir, 'SKILL.md'), '---\nname: e\ndescription: "bad \\uZZZZ \\UFFFFFFFF"\n---\n# H\n')
    assert.deepEqual(lintSkill(dir), [])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('descriptionValue keeps the backslash of an unclosed double-quoted value that ends in one', () => {
  // yaml 2.9.1 reports the value as unclosed; the escape character is missing, so the backslash stays as written.
  assert.equal(descriptionValue('---\ndescription: "abc\\\n---\n# H\n'), 'abc\\')
})

test('description-too-long counts the parsed description in characters, at most 1024, in every scalar style', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-description-'))
  try {
    // ő is two bytes in UTF-8 and 𝔸 two UTF-16 code units, and each is one character.
    const text = (length) => {
      const characters = [...`ő𝔸${' word'.repeat(length)}`].slice(0, length)
      if (characters.at(-1) === ' ') characters[length - 1] = 'x'
      return characters.join('')
    }
    const styles = {
      plain: (value) => `description: ${value}`,
      'plain on later lines': (value) => `description:\n  ${value.replace(/ /g, '\n  ')}`,
      'single-quoted': (value) => `description: '${value}'`,
      'double-quoted': (value) => `description: "${value}"`,
      folded: (value) => `description: >-\n  ${value.replace(/ /g, '\n  ')}`,
      literal: (value) => `description: |-\n  ${value}`,
    }
    for (const [style, source] of Object.entries(styles)) {
      for (const length of [1024, 1025]) {
        const value = text(length)
        assert.equal([...value].length, length)
        writeFileSync(join(dir, 'SKILL.md'), `---\nname: d\n${source(value)}\n---\n# H\n`)
        assert.equal(descriptionValue(readFileSync(join(dir, 'SKILL.md'), 'utf8')), value, style)
        const expected = length > 1024 ? [['description-too-long', 'SKILL.md', `description is ${length} characters (max 1024); put the main use case first and shorten the rest`]] : []
        assert.deepEqual(lintSkill(dir).map((f) => [f.rule, f.file, f.message]), expected, `${style} ${length}`)
      }
    }
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('linkTargets and extractReferences handle link titles, fences, blockquotes and multi-backtick code spans', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-links-'))
  try {
    mkdirSync(join(dir, 'scripts'), { recursive: true })
    writeFileSync(join(dir, 'scripts', 'run.sh'), '#!/bin/sh\necho ok\n')
    writeFileSync(join(dir, 'scripts', 'other.sh'), '#!/bin/sh\necho ok\n')
    writeFileSync(
      join(dir, 'SKILL.md'),
      [
        '---',
        'name: links',
        'description: Links.',
        '---',
        'Run [sq](scripts/run.sh \'helper\') and [par](scripts/other.sh (helper)).',
        '',
        '````markdown',
        '```',
        '[fenced](scripts/missing-fence.sh)',
        '```',
        '````',
        '',
        '> ```',
        '> [quoted](scripts/missing-quote.sh)',
        '> ```',
        '',
        '`` `[code](scripts/missing-code.sh)` ``',
        '',
        '    [indented](scripts/missing-ind.sh)',
        '',
      ].join('\n')
    )
    assert.deepEqual(lintSkill(dir), [])
    assert.deepEqual([...linkTargets("[h](scripts/run.sh 'title') and [p](scripts/other.sh (title))")].sort(), ['scripts/other.sh', 'scripts/run.sh'])
    assert.deepEqual(extractReferences('```sh\nreferences/fake.md\n```'), [])
    assert.ok(extractReferences('``use `x` references/a.md``').includes('references/a.md'))
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('a file with CR or CR LF line endings is read line by line as CommonMark reads it', () => {
  const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-cr-'))
  try {
    const dir = join(workspace, '.agents', 'skills', 'cr')
    mkdirSync(join(dir, 'references'), { recursive: true })
    // A definition target and a Dockerfile example are skipped only when CR ends a line.
    // The fixture is kept with LF, because git may rewrite a committed CR file.
    writeFileSync(join(dir, 'SKILL.md'), readFileSync(join(fixtures, 'cr', 'SKILL.fixture.md'), 'utf8').replace(/\n/g, '\r'))
    writeFileSync(join(dir, 'references', 'guide.md'), `${'line\r\n'.repeat(101)}`)
    assert.deepEqual(lintSkill(dir).map((f) => [f.rule, f.file, f.message.split(', a script')[0]]), [
      ['reference-missing-toc', 'references/guide.md', '101 lines and no table of contents in its first 40 lines'],
      ['outside-script-reference', 'SKILL.md', `line 8 names ${['', 'opt', 'tools', 'y.sh'].join('/')}`],
    ])
    writeFileSync(join(dir, 'SKILL.md'), `---\rname: cr\rdescription: CR.\r---\r[Guide](references/guide.md)\r${'x\r'.repeat(500)}`)
    writeFileSync(join(dir, 'references', 'guide.md'), 'short\r')
    assert.deepEqual(lintSkill(dir).map((f) => f.rule), ['skill-md-too-long'])
  } finally {
    rmSync(workspace, { recursive: true, force: true })
  }
})

test('unlinked-helper accepts a helper that SKILL.md links with a markdown link', () => {
  assert.deepEqual(findings('linked-helper'), [])
})

test('unlinked-helper skips test fixtures and files nested-reference already flags', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-unlinked-'))
  try {
    mkdirSync(join(dir, 'scripts/test/fixtures'), { recursive: true })
    writeFileSync(join(dir, 'SKILL.md'), '---\nname: skips\ndescription: Skips.\n---\n[Guide](guide.txt)\n')
    writeFileSync(join(dir, 'guide.txt'), 'See `detail.txt`\n')
    writeFileSync(join(dir, 'detail.txt'), 'x\n')
    writeFileSync(join(dir, 'scripts/test/fixtures/data.json'), '{}\n')
    assert.deepEqual(lintSkill(dir).map((f) => [f.rule, f.file]), [['nested-reference', 'detail.txt']])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('CLI preserves JSON finding shape and exit codes', () => {
  const run = (...args) => spawnSync(process.execPath, [cli, ...args], { encoding: 'utf8' })
  const invalid = run(materialize('plain-colon'), '--json')
  assert.equal(invalid.status, 1)
  assert.equal(invalid.stderr, '')
  const report = JSON.parse(invalid.stdout)
  assert.equal(report.ok, false)
  assert.equal(report.skills_checked, 1)
  assert.deepEqual(report.findings, findings('plain-colon'))
  assert.deepEqual(Object.keys(report.findings[0]).sort(), ['file', 'message', 'rule', 'skill'])
  const clean = run(materialize('clean'), '--json')
  assert.equal(clean.status, 0)
  assert.equal(JSON.parse(clean.stdout).ok, true)
  const usage = run()
  assert.equal(usage.status, 2)
  assert.equal(usage.stdout, '')
  assert.equal(usage.stderr, 'usage: node scripts/skill-lint.mjs <skill-dir | root-dir> [--json] [--help]\n')
  const extra = run(materialize('clean'), 'extra')
  assert.equal(extra.status, 2)
  assert.equal(extra.stdout, '')
  assert.equal(extra.stderr, 'usage: node scripts/skill-lint.mjs <skill-dir | root-dir> [--json] [--help]\n')
  for (const flag of ['--help', '-h']) {
    const help = run(flag)
    assert.equal(help.status, 0)
    assert.equal(help.stderr, '')
    assert.equal(help.stdout, 'usage: node scripts/skill-lint.mjs <skill-dir | root-dir> [--json] [--help]\n')
  }
})

test('help names every long option and environment variable the script reads', () => {
  const result = spawnSync(process.execPath, [cli, '--help'], { encoding: 'utf8' })
  assert.equal(result.status, 0)
  assert.equal(result.stderr, '')
  const help = result.stdout
  const source = readFileSync(cli, 'utf8')
  const mainSrc = source.slice(source.indexOf('export function main('))
  const options = new Set([...mainSrc.matchAll(/'(--[a-z][a-z-]*)'/g)].map((m) => m[1]))
  const envVars = new Set([...source.matchAll(/process\.env\.([A-Z0-9_]+)/g)].map((m) => m[1]))
  assert.ok(options.size >= 2)
  for (const option of options) assert.ok(help.includes(option), option)
  for (const envVar of envVars) assert.ok(help.includes(envVar), envVar)
})

test('percent-encoded link targets are decoded and link targets match exact letter case on every platform', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-uri-case-'))
  try {
    mkdirSync(join(dir, 'references'), { recursive: true })
    writeFileSync(join(dir, 'my file.md'), 'notes\n')
    writeFileSync(join(dir, 'references', 'a.md'), 'See [file](my%20file.md).\n')
    writeFileSync(join(dir, 'references', 'guide.md'), 'notes\n')
    writeFileSync(
      join(dir, 'SKILL.md'),
      '---\nname: uri-case\ndescription: x\n---\n[File](my%20file.md) and [A](references/a.md) and [Guide](references/guide.md).\n',
    )
    assert.deepEqual(lintSkill(dir), [])

    writeFileSync(
      join(dir, 'SKILL.md'),
      '---\nname: uri-case\ndescription: x\n---\n[File](my%20file.md) and [A](references/a.md) and [Bad](bad%ZZ.md) and [Wrong](references/Guide.md).\n',
    )
    assert.deepEqual(
      lintSkill(dir).map((f) => [f.rule, f.file]),
      [
        ['missing-reference', 'SKILL.md'],
        ['missing-reference', 'SKILL.md'],
        ['unlinked-helper', 'references/guide.md'],
      ],
    )
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('leading UTF-8 BOM is ignored so SKILL.md frontmatter rules run', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-bom-'))
  try {
    assert.equal(skillBody('\uFEFF---\nname: bom\n---\nbody\n'), 'body\n')
    writeFileSync(join(dir, 'SKILL.md'), '\uFEFF---\nname: bom\ndescription: x: y\n---\nbody\n')
    assert.deepEqual(lintSkill(dir).map((f) => f.rule), ['frontmatter-plain-scalar'])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('instruction-file-reference flags every file that names the workspace instruction file', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-instruction-'))
  try {
    mkdirSync(join(dir, 'references'))
    mkdirSync(join(dir, 'scripts', 'test', 'fixtures'), { recursive: true })
    writeFileSync(join(dir, 'SKILL.md'), `---\nname: x\ndescription: x\n---\n# X\n\nSee the [notes](references/notes.md) and [run](scripts/run.sh).\nThe rule is in the ${INSTRUCTION_FILE_NAME} "Rules" section.\n`)
    writeFileSync(join(dir, 'references', 'notes.md'), `first line\nread \`${INSTRUCTION_FILE_NAME.toLowerCase()}\` first\n`)
    writeFileSync(join(dir, 'scripts', 'run.sh'), `#!/bin/sh\ncat ../../${INSTRUCTION_FILE_NAME}\n`)
    writeFileSync(join(dir, 'scripts', 'test', 'fixtures', 'sample.md'), `${INSTRUCTION_FILE_NAME} is test data here\n`)
    const actual = lintSkill(dir).filter((f) => f.rule === 'instruction-file-reference')
    assert.deepEqual(actual.map((f) => [f.file, f.message.match(/line (\d+)/)[1]]), [['SKILL.md', '8'], ['references/notes.md', '2'], ['scripts/run.sh', '2']])
    writeFileSync(join(dir, 'SKILL.md'), `---\nname: x\ndescription: x\n---\n# X\n\nSee the [notes](references/notes.md) and [run](scripts/run.sh). MY${INSTRUCTION_FILE_NAME}x, é${INSTRUCTION_FILE_NAME} and ${INSTRUCTION_FILE_NAME}é are not the file.\n`)
    writeFileSync(join(dir, 'references', 'notes.md'), 'the rule is written here\n')
    writeFileSync(join(dir, 'scripts', 'run.sh'), '#!/bin/sh\necho ok\n')
    assert.deepEqual(lintSkill(dir).filter((f) => f.rule === 'instruction-file-reference'), [])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('a path in prose whose name holds a letter outside ASCII is read in full', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-unicode-'))
  try {
    mkdirSync(join(dir, 'references'))
    // SKILL.md names the file in prose, so it is one level deep and only lacks a link.
    writeFileSync(join(dir, 'SKILL.md'), '---\nname: x\ndescription: x\n---\n# X\n\nRead the [guide](references/guide.md). See references/café.md too.\n')
    writeFileSync(join(dir, 'references', 'guide.md'), '[café](café.md)\n')
    writeFileSync(join(dir, 'references', 'café.md'), 'notes\n')
    assert.deepEqual(lintSkill(dir).map((f) => [f.rule, f.file]), [['unlinked-helper', 'references/café.md']])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('outside-script-reference accepts a script of the skill named through a workspace folder that links to the skills folder', () => {
  const workspace = mkdtempSync(join(tmpdir(), 'skill-lint-alias-'))
  try {
    const dir = join(workspace, '.agents', 'skills', 'alias')
    for (const skill of ['alias', 'other']) {
      mkdirSync(join(workspace, '.agents', 'skills', skill, 'scripts'), { recursive: true })
      writeFileSync(join(workspace, '.agents', 'skills', skill, 'scripts', 'run.sh'), '')
    }
    mkdirSync(join(workspace, '.claude'))
    symlinkSync(join('..', '.agents', 'skills'), join(workspace, '.claude', 'skills'))
    writeFileSync(join(dir, 'SKILL.md'), '---\nname: alias\ndescription: x\n---\n\nRun `sh .claude/skills/alias/scripts/run.sh` ([scripts/run.sh](scripts/run.sh)).\n\nRun `sh .claude/skills/other/scripts/run.sh`.\n')
    assert.deepEqual(lintSkill(dir).map((f) => [f.rule, f.message.match(/line (\d+)/)[1]]), [['outside-script-reference', '8']])
  } finally {
    rmSync(workspace, { recursive: true, force: true })
  }
})

test('outside-script-reference ignores a candidate path holding a backslash such as a regex literal, while still flagging POSIX paths', () => {
  const dir = mkdtempSync(join(tmpdir(), 'skill-lint-backslash-'))
  try {
    mkdirSync(join(dir, 'scripts'))
    writeFileSync(join(dir, 'SKILL.md'), '---\nname: backslash\ndescription: x\n---\n\nSee [scripts/helper.mjs](scripts/helper.mjs).\n')
    writeFileSync(join(dir, 'scripts', 'helper.mjs'), "export const strip = (name) => name.replace(/\\.js$/, '');\n")
    assert.deepEqual(lintSkill(dir), [])
    const absPath = ['', 'abs', 'path', 'x.mjs'].join('/')
    writeFileSync(join(dir, 'scripts', 'helper.mjs'), `export const strip = (name) => name.replace(/\\.js$/, '');\nconst other = '${absPath}';\n`)
    assert.deepEqual(lintSkill(dir).map((finding) => [finding.rule, finding.file, finding.message.split(', a script')[0]]), [
      ['outside-script-reference', 'scripts/helper.mjs', `line 2 names ${absPath}`],
    ])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('readMarkdown reads Markdown blocks and link reference definitions the way CommonMark 0.31.2 does', () => {
  // Recorded from the reference implementation by test/support/record-markdown-blocks.mjs.
  const documents = JSON.parse(readFileSync(fileURLToPath(new URL('./fixtures/markdown-blocks/commonmark-0.31.2.json', import.meta.url)), 'utf8'))
  assert.equal(documents.length, 102 * 102 + 2000)
  // A label as commonmark.js keys its definitions (normalizeReference in lib/inlines.js).
  const normalize = (label) => label.slice(1, -1).trim().replace(/[ \t\r\n]+/g, ' ').toLowerCase().toUpperCase()
  for (const { text, examples, labels = [] } of documents) {
    const read = readMarkdown(text)
    assert.deepEqual([...read.examples].sort((a, b) => a - b), examples, JSON.stringify(text))
    assert.deepEqual([...new Set(read.definitions.map((d) => normalize(d.label)))].sort(), labels, JSON.stringify(text))
  }
})

test('readMarkdown reads emphasis and strikethrough delimiters, text backticks and inline link destinations the way the reference does', () => {
  // Recorded from micromark with GFM strikethrough by test/support/record-inline-markup.mjs;
  // a document without ~ only when commonmark.js reads it the same.
  const documents = JSON.parse(readFileSync(fileURLToPath(new URL('./fixtures/markdown-inline/micromark-4.0.3.json', import.meta.url)), 'utf8'))
  assert.equal(documents.length, 3000)
  const sorted = (list) => list.sort((a, b) => a[0] - b[0] || a[1] - b[1])
  for (const { text, markup, links } of documents) {
    const read = readMarkdown(text)
    assert.deepEqual(sorted([...read.markup].flatMap(([line, columns]) => [...columns].map((column) => [line, column]))), markup, JSON.stringify(text))
    assert.deepEqual(sorted(read.links.map(({ line, column }) => [line, column])), links, JSON.stringify(text))
  }
})

test('unlinked-helper, missing-reference and nested-reference ignore unclosed frontmatter blocks and links only in frontmatter', () => {
  const summarize = (name) => findings(name).map((f) => [f.rule, f.file, f.message])
  assert.deepEqual(summarize('frontmatter-unclosed-block'), [
    ['missing-reference', 'SKILL.md', 'links to "references/missing.md", which does not exist in the skill'],
  ])
  assert.deepEqual(summarize('frontmatter-folded-comment'), [
    ['missing-reference', 'SKILL.md', 'links to "references/missing.md", which does not exist in the skill'],
  ])
  assert.deepEqual(summarize('frontmatter-only-links'), [
    ['unlinked-helper', 'references/deep.md', 'SKILL.md does not link it with a markdown link [text](path)'],
    ['unlinked-helper', 'references/guide.md', 'SKILL.md does not link it with a markdown link [text](path)'],
    ['unlinked-helper', 'scripts/run.sh', 'SKILL.md does not link it with a markdown link [text](path)'],
  ])
})

test('spaced dot-slash paths follow workspace and climbing rules, and carried tags track srcset commas and placeholder closes', () => {
  const ws = mkdtempSync(join(tmpdir(), 'skill-lint-spaced-dot-'))
  try {
    for (const wf of WORKSPACE_FILES) {
      mkdirSync(join(ws, wf, '..'), { recursive: true })
      writeFileSync(join(ws, wf), '')
    }
    const dir = join(ws, '.agents', 'skills', 'spaced-dot')
    mkdirSync(dir, { recursive: true })
    const staticPath = (name) => ['', 'static', name].join('/')
    writeFileSync(join(dir, 'SKILL.md'), [
      '---',
      'name: spaced-dot',
      'description: x',
      '---',
      '',
      'Workspace spaced: ".agents/./my scripts/spaced.sh" ".agents/../my scripts/spaced.sh" ".claude/../my scripts/spaced.sh"',
      'Relative dot without parent climb: "a/./my tools/b.sh"',
      'Relative dot climbing out: "a/./../../my tools/c.sh" and "./../../my tools/d.sh"',
      'Workspace dot unspaced: ".agents/./scripts/fixture-tool.sh"',
      `<img srcset="${staticPath('a.js')} 1x,`,
      `  ${staticPath('b.js')} 2x">`,
      `<img srcset="${staticPath('a.js')}`,
      `  ${outsidePath('srcset-nocomma.sh')}">`,
      '<custom-el',
      `  a="1">${outsidePath('ph-carry-closed.sh')}`,
      '</custom-el>',
      '<custom-open',
      `  a="1">${outsidePath('ph-carry-open.sh')}`,
      '',
    ].join('\n'))
    assert.deepEqual(
      lintSkill(dir).map((f) => f.message.split(', a script')[0]),
      [
        'line 8 names a/./../../my tools/c.sh',
        'line 8 names ./../../my tools/d.sh',
        'line 9 names .agents/./scripts/fixture-tool.sh',
        `line 13 names ${outsidePath('srcset-nocomma.sh')}`,
        `line 15 names ${outsidePath('ph-carry-closed.sh')}`,
      ],
    )
  } finally {
    rmSync(ws, { recursive: true, force: true })
  }
})

// Work on 4N may cost at most 64 times the work on N/4. Between these sizes linear work costs 16 times as much and
// quadratic work 256 times, so the limit is a factor of 4 away from both. With N and 4N the distance is only a factor
// of 2, which the disturbance uses up. Measured with 12 copies of this file side by side on four cores and with 16 on
// two: the ratio of linear work was at most 42 and that of quadratic work at least 170.
const SIZE_FACTOR = 4
const LARGEST_RATIO = 64
const WARM_UP_SIZE = 64
// Only a ratio that is still too large takes more rounds.
const FEWEST_ROUNDS = 3
const MOST_ROUNDS = 5

// The processor time of this process in milliseconds; the runner gives each test file a process of its own. A clock
// on the wall also counts the time in which the operating system runs other processes, so the result would depend on
// the load of the machine. This time still contains the helper threads of V8 (garbage collector, compiler): with them
// it reached three times the time of the thread that runs the linter. process.threadCpuUsage() leaves them out, but on
// Linux it moves in steps of a millisecond.
function processorTime(run) {
  const before = process.cpuUsage()
  run()
  const { user, system } = process.cpuUsage(before)
  return (user + system) / 1000
}

// measure(size) returns the processor time of the work on an input of that size. A disturbance only adds time,
// so the smallest of the rounds is the closest to the cost of the work itself. N/4 is cheap, so each round measures
// it before and after 4N: a disturbed N/4 would make the ratio too small and let quadratic work pass.
function assertLinear(label, measure, n) {
  measure(WARM_UP_SIZE)
  let small = Infinity
  let large = Infinity
  for (let round = 1; round <= MOST_ROUNDS; round++) {
    small = Math.min(small, measure(n / SIZE_FACTOR))
    large = Math.min(large, measure(n * SIZE_FACTOR))
    small = Math.min(small, measure(n / SIZE_FACTOR))
    if (round >= FEWEST_ROUNDS && large <= LARGEST_RATIO * small) return
  }
  assert.fail(`${label}: ${SIZE_FACTOR}N (${large.toFixed(1)} ms) exceeded ${LARGEST_RATIO} * N/${SIZE_FACTOR} (${small.toFixed(1)} ms) at N=${n}`)
}

test('assertLinear rejects quadratic work', () => {
  const quadratic = (size) => {
    let sum = 0
    for (let i = 0; i < size; i++) for (let j = 0; j < size; j++) sum = (sum + i * j) | 0
    return sum
  }
  assert.throws(() => assertLinear('quadratic', (k) => processorTime(() => quadratic(k)), 2000), /quadratic: 4N .* exceeded 64 \* N\/4/)
})

function assertLinearSkill(label, buildMd, n) {
  const measure = (size) => {
    const dir = mkdtempSync(join(tmpdir(), 'skill-lint-perf-'))
    try {
      writeFileSync(join(dir, 'SKILL.md'), buildMd(size))
      return processorTime(() => lintSkill(dir))
    } finally {
      rmSync(dir, { recursive: true, force: true })
    }
  }
  assertLinear(label, measure, n)
}

const SAMPLE_PLAIN = '/o/a' + '.sh'
const SAMPLE_PLACEHOLDER_PATH = '/opt/a' + '.sh'

for (const [label, n, buildMd] of [
  ['plainScriptPaths repeated plain paths on one line', 8000, (k) => `---\nname: x\n---\n\n${`x ${SAMPLE_PLAIN} `.repeat(k)}\n`],
  ['buildTagContext and scanTag with repeated <b on one line', 2500, (k) => `---\nname: x\n---\n\n${`<b ${SAMPLE_PLAIN} `.repeat(k)}\n`],
  ['scriptPaths spans check with repeated backtick tokens', 8000, (k) => `---\nname: x\n---\n\n${`\`x\` ${SAMPLE_PLAIN} `.repeat(k)}\n`],
  ['quotedScriptPaths repeated non-path tokens in quotes', 20000, (k) => `---\nname: x\n---\n\n"${'a '.repeat(k)}"\n`],
  ['quotedPathEnd repeated dots in double-quoted spaced token', 32000, (k) => `---\nname: x\n---\n\n"/opt/${'. '.repeat(k)}"\n`],
  ['quotedSpanEnd repeated escaped quotes in YAML frontmatter', 60000, (k) => `---\nname: "x${'\\" '.repeat(k)}\n---\n\nbody\n`],
  ['innerQuotes repeated inner single-quoted tokens', 16000, (k) => `---\nname: x\n---\n\n"${"'/a' ".repeat(k)}"\n`],
  ['innerQuotes unclosed quote with repeated medial apostrophes', 10000, (k) => `---\nname: x\n---\n\n"' ${"a'b ".repeat(k)}"\n`],
  ['closedLater repeated unclosed placeholder lines', 4000, (k) => `---\nname: x\n---\n\n${`<x>${SAMPLE_PLACEHOLDER_PATH}\n`.repeat(k)}`],
  ['bareDestinationEnd repeated unmatched link openers in lintSkill', 20000, (k) => `---\nname: x\n---\n\n${'[a]('.repeat(k)}\n`],
  ['readInline repeated unclosed HTML comments', 16000, (k) => `---\nname: x\n---\n\n${'a <!-- x '.repeat(k)}>\n`],
  ['readInline repeated unclosed processing instructions', 16000, (k) => `---\nname: x\n---\n\n${'a <? x '.repeat(k)}>\n`],
  ['readInline repeated unclosed CDATA sections', 16000, (k) => `---\nname: x\n---\n\n${'a <![CDATA[ x '.repeat(k)}>\n`],
  ['plainScriptPaths repeated ../ segments without script extension', 40000, (k) => `---\nname: x\n---\n\n${'../'.repeat(k)}\n`],
  ['readMarkdown deeply nested list markers on one line', 24000, (k) => `---\nname: x\n---\n\n${'- '.repeat(k)}a\n`],
  ['bareDestinationEnd long chunks before )', 1500, (k) => `---\nname: x\n---\n\n${('[a](' + 'x'.repeat(65)).repeat(k)})\n\n${('[a](' + 'x'.repeat(65) + ' ').repeat(k)})\n`],
  ['closeBracket nested openers before links', 6000, (k) => `---\nname: x\n---\n\n${'['.repeat(k)}${'[a](x)'.repeat(k)}\n`],
  ['rawLineLastCloses repeated unclosed placeholders in body', 6000, (k) => `---\nname: x\n---\n\n${`<x>${SAMPLE_PLACEHOLDER_PATH} `.repeat(k)}\n`],
  ['plainLineLastCloses repeated unclosed placeholders in front matter', 16000, (k) => `---\nname: x\ndesc: "${`<x>${SAMPLE_PLACEHOLDER_PATH} `.repeat(k)}"\n---\n\nbody\n`],
  ['buildTagContext multiline open tag attribute lines', 4000, (k) => `---\nname: x\n---\n\n<img\n${'alt="x"\n'.repeat(k)}src="${SAMPLE_PLACEHOLDER_PATH}">\n`],
  ['plainScriptPaths repeated /? tokens', 60000, (k) => `---\nname: x\n---\n\n${'/?'.repeat(k)}\n`],
  ['plainScriptPaths repeated =/ tokens', 60000, (k) => `---\nname: x\n---\n\n${'=/'.repeat(k)}\n`],
  ['plainScriptPaths repeated ~/? tokens', 30000, (k) => `---\nname: x\n---\n\n${'~/?'.repeat(k)}\n`],
  ['plainScriptPaths repeated $HOME/? tokens', 25000, (k) => `---\nname: x\n---\n\n${'$HOME/?'.repeat(k)}\n`],
  ['quotedScriptPaths repeated /? tokens in double quotes', 60000, (k) => `---\nname: x\n---\n\n"${'/?'.repeat(k)}"\n`],
  ['quotedScriptPaths repeated /? tokens in backticks', 60000, (k) => `---\nname: x\n---\n\n\`${'/?'.repeat(k)}\`\n`],
  ['plainScriptPaths repeated /? tokens in front matter', 60000, (k) => `---\nname: x\ndesc: ${'/?'.repeat(k)}\n---\n\nbody\n`],
  ['urlSpans repeated a+ tokens', 60000, (k) => `---\nname: x\n---\n\n${'a+'.repeat(k)}\n`],
  ['readInline repeated **a*c_ delimiter runs', 12000, (k) => `---\nname: x\n---\n\n${'**a*c_'.repeat(k)}\n`],
  ['descriptionValue long space runs in a plain description', 20000, (k) => `---\nname: x\ndescription: a${' '.repeat(k)}b\n  c${' '.repeat(k)}d\n---\n\nbody\n`],
  ['descriptionValue long space runs in a double-quoted description', 20000, (k) => `---\nname: x\ndescription: "a${' '.repeat(k)}b\n  c"\n---\n\nbody\n`],
  ['descriptionValue many lines in a plain description', 20000, (k) => `---\nname: x\ndescription: a\n${'  b\n'.repeat(k)}---\n\nbody\n`],
  ['descriptionValue many lines in a double-quoted description', 20000, (k) => `---\nname: x\ndescription: "a\n${'  b\n'.repeat(k)}  c"\n---\n\nbody\n`],
  ['ATX heading closing sequence after a long space run', 20000, (k) => `---\nname: x\n---\n\n# a${' '.repeat(k)}b\n`],
]) {
  test(`linear time: ${label}`, () => {
    assertLinearSkill(label, buildMd, n)
  })
}

test('linear time: extractReferences and linkTargets on repeated unmatched [a](', () => {
  assertLinear('extractReferences [a](', (k) => processorTime(() => extractReferences('[a]('.repeat(k))), 40000)
  assertLinear('linkTargets [a](', (k) => processorTime(() => linkTargets('[a]('.repeat(k))), 40000)
})

// text-lint reads the addresses of a text that has a finding, so each of these texts has one.
for (const [label, n, build] of [
  ['openers of a link', 2000, (k) => `${'[a]('.repeat(k)})`],
  ['openers of a link in angle brackets', 8000, (k) => `${'[a](<'.repeat(k)}>)`],
  ['opening brackets', 20000, (k) => '['.repeat(k)],
  ['opening and closing brackets', 10000, (k) => `${'['.repeat(k)}${']'.repeat(k)}`],
  ['opening parentheses in an address', 20000, (k) => `[a](${'('.repeat(k)}`],
  ['pairs of parentheses in an address', 20000, (k) => `[a](${'()'.repeat(k)}`],
  ['nested parentheses in an address', 20000, (k) => `[a](${'('.repeat(k)}${')'.repeat(k)}`],
  ['openers of an automatic link', 20000, (k) => `${'<a:'.repeat(k)}>`],
  ['definitions', 5000, (k) => '[a]: b\n'.repeat(k)],
  ['links', 5000, (k) => '[a](b) '.repeat(k)],
  ['dashes in prose', 2000, (k) => 'a -- b\n'.repeat(k)],
  ['dashes beside links', 2000, (k) => '[a](b) x -- y '.repeat(k)],
]) {
  test(`linear time: lintText on ${label}`, () => {
    assertLinear(label, (k) => processorTime(() => lintText(`x -- y ${build(k)}\n\n${build(k)}`, 'sample.md')), n)
  })
}
