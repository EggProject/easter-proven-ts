import { test as runTest } from 'node:test';
import assert from 'node:assert/strict';
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const skill = fileURLToPath(new URL('../..', import.meta.url));

// The script needs python3. Without it the tests are skipped with a notice, but in continuous integration they fail.
const skip = !process.env.CI && !process.env.GITHUB_ACTIONS && spawnSync('python3', ['--version']).status !== 0 && 'python3 is missing';
const test = (name, body) => runTest(name, { skip }, body);

// The script finds its root from its own path, so the copy checks itself.
function check(change = () => {}) {
  const copy = mkdtempSync(join(tmpdir(), 'sync-principles-'));
  try {
    cpSync(skill, copy, { recursive: true });
    change(copy);
    const { status, stderr } = spawnSync('python3', [join(copy, 'scripts/sync-principles'), '--check'], { encoding: 'utf8' });
    return { status, stderr };
  } finally {
    rmSync(copy, { recursive: true, force: true });
  }
}

function rewrite(copy, from, to) {
  const file = join(copy, 'SKILL.md');
  const text = readFileSync(file, 'utf8');
  assert.ok(text.includes(from), `SKILL.md does not hold ${JSON.stringify(from)}`);
  writeFileSync(file, text.replace(from, to));
}

test('the committed skill passes the check', () => {
  assert.deepEqual(check(), { status: 0, stderr: '' });
});

test('a missing hand-written reference is reported', () => {
  const result = check(copy => rmSync(join(copy, 'references/maintaining.md')));
  assert.deepEqual(result, { status: 1, stderr: 'references/maintaining.md: missing\n' });
});

test('a hand-written reference that SKILL.md does not link is reported', () => {
  const result = check(copy => {
    const file = join(copy, 'SKILL.md');
    writeFileSync(file, readFileSync(file, 'utf8').replaceAll('references/maintaining.md', ''));
  });
  assert.deepEqual(result, { status: 1, stderr: 'SKILL.md: does not link references/maintaining.md\n' });
});

test('a reference that is neither generated nor hand-written is reported', () => {
  const result = check(copy => writeFileSync(join(copy, 'references/stray.md'), '# Stray\n'));
  assert.deepEqual(result, { status: 1, stderr: 'references/stray.md: not generated from the snapshot and not hand-written\n' });
});

test('a table row that the description does not name is reported', () => {
  const result = check(copy => rewrite(copy, '\n\n## Principles', '\n| Writing a release note | `steel-thread-first` |\n\n## Principles'));
  assert.deepEqual(result, { status: 1, stderr: 'SKILL.md: the description does not name the "Starting points" row "Writing a release note"\n' });
});

test('a reworded table row that the description no longer holds is reported, be it the first, a middle or the last', () => {
  const rows = ['Fixing a bug', 'Choosing a tool or a dependency', 'CI, builds, pipelines and agent runs'];
  const result = check(copy => rows.forEach(row => rewrite(copy, `| ${row} |`, `| Not ${row} |`)));
  const stderr = rows.map(row => `SKILL.md: the description does not name the "Starting points" row "Not ${row}"\n`).join('');
  assert.deepEqual(result, { status: 1, stderr });
});

test('an indented table row that the description does not name is reported', () => {
  const result = check(copy => rewrite(copy, '| Fixing a bug |', ' | Writing a release note | `steel-thread-first` |\n| Fixing a bug |'));
  assert.deepEqual(result, { status: 1, stderr: 'SKILL.md: the description does not name the "Starting points" row "Writing a release note"\n' });
});

test('a reworded first row under an indented header line is reported', () => {
  const result = check(copy => {
    rewrite(copy, '| The work |', ' | The work |');
    rewrite(copy, '| Fixing a bug |', '| Repairing a defect |');
  });
  assert.deepEqual(result, { status: 1, stderr: 'SKILL.md: the description does not name the "Starting points" row "Repairing a defect"\n' });
});

test('the description names a row in any letter case and line wrapping', () => {
  const result = check(copy => rewrite(copy, 'fixing a bug', 'FIXING\n  A   BUG'));
  assert.deepEqual(result, { status: 0, stderr: '' });
});

test('a SKILL.md without the "Starting points" table is reported', () => {
  const result = check(copy => rewrite(copy, '### Starting points', '### Where to start'));
  assert.deepEqual(result, { status: 1, stderr: 'SKILL.md: no table row under "### Starting points"\n' });
});

test('a SKILL.md without a description is reported', () => {
  const result = check(copy => rewrite(copy, 'description: >-', 'summary: >-'));
  assert.deepEqual(result, { status: 1, stderr: 'SKILL.md: the frontmatter has no description\n' });
});

test('a SKILL.md without frontmatter is reported', () => {
  const result = check(copy => {
    const file = join(copy, 'SKILL.md');
    writeFileSync(file, readFileSync(file, 'utf8').replace(/^---\n.*?\n---\n/s, ''));
  });
  assert.deepEqual(result, { status: 1, stderr: 'SKILL.md: the frontmatter has no description\n' });
});

test('a row that only a later frontmatter key names is reported', () => {
  const result = check(copy => rewrite(copy, ' CI, builds', '\nnote: CI, builds'));
  assert.deepEqual(result, { status: 1, stderr: 'SKILL.md: the description does not name the "Starting points" row "CI, builds, pipelines and agent runs"\n' });
});
