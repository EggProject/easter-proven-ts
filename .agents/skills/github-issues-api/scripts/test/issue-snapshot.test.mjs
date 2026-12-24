import { test as runTest } from 'node:test';
import assert from 'node:assert/strict';
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import { tmpdir } from 'node:os';
import { delimiter, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const script = fileURLToPath(new URL('../issue-snapshot.sh', import.meta.url));

// The script and the fake gh need jq. Without it the tests are skipped with a notice, but in continuous integration they fail.
const skip = !process.env.CI && !process.env.GITHUB_ACTIONS && spawnSync('jq', ['--version']).status !== 0 && 'jq is missing';
const test = (name, body) => runTest(name, { skip }, body);

// The fake gh records its arguments and answers from a table: path without the query -> { pages } or { error, body }.
// It filters each page with jq, as gh does. After an error gh prints the unfiltered body on stdout and exits with 1.
const fakeGh = `#!${process.execPath}
const { appendFileSync, readFileSync } = require('node:fs');
const { spawnSync } = require('node:child_process');
const args = process.argv.slice(2);
appendFileSync(process.env.FAKE_GH_LOG, JSON.stringify(args) + '\\n');
const path = args.find(arg => arg.startsWith('repos/')).split('?')[0];
const answer = JSON.parse(readFileSync(process.env.FAKE_GH_ANSWERS, 'utf8'))[path];
if (answer.error) {
  process.stdout.write(answer.body);
  process.stderr.write('gh: ' + answer.error + '\\n');
  process.exitCode = 1;
} else {
  const pages = args.includes('--paginate') ? answer.pages : answer.pages.slice(0, 1);
  const filter = args.includes('--jq') ? args[args.indexOf('--jq') + 1] : '.';
  const jq = spawnSync('jq', ['-r', '-c', filter], { input: pages.map(page => JSON.stringify(page)).join('\\n'), encoding: 'utf8' });
  if (jq.status !== 0) throw new Error('jq: ' + jq.stderr);
  process.stdout.write(jq.stdout);
}
`;

const BASE = 'repos/owner/repository/issues/7';
const NO_PARENT = { error: 'No parent issue found (HTTP 404)', body: '{"message":"No parent issue found","status":"404"}' };
const issue = {
  number: 7, node_id: 'I_7', id: 700, state: 'open', state_reason: null, title: 'not part of the snapshot',
  status: { id: 1, name: 'Backlog' }, type: { name: 'Task' },
  sub_issues_summary: { total: 3 }, issue_dependencies_summary: { blocked_by: 1 },
};
// An issue with nothing beside it.
const alone = {
  [BASE]: { pages: [{ ...issue, type: null }] },
  [`${BASE}/parent`]: NO_PARENT,
  [`${BASE}/sub_issues`]: { pages: [[]] },
  [`${BASE}/dependencies/blocked_by`]: { pages: [[]] },
  [`${BASE}/dependencies/blocking`]: { pages: [[]] },
  [`${BASE}/relates_to`]: { pages: [[]] },
  [`${BASE}/issue-field-values`]: { pages: [[]] },
};

function run(answers, args = ['owner/repository', '7']) {
  const dir = mkdtempSync(join(tmpdir(), 'issue-snapshot-'));
  try {
    const paths = { gh: join(dir, 'gh'), log: join(dir, 'calls.jsonl'), answers: join(dir, 'answers.json'), temporary: join(dir, 'temporary') };
    mkdirSync(paths.temporary);
    writeFileSync(paths.gh, fakeGh);
    chmodSync(paths.gh, 0o755);
    writeFileSync(paths.log, '');
    writeFileSync(paths.answers, JSON.stringify(answers));
    const { status, stdout, stderr } = spawnSync('bash', [script, ...args], {
      encoding: 'utf8',
      env: {
        ...process.env, PATH: dir + delimiter + process.env.PATH, TMPDIR: paths.temporary,
        FAKE_GH_LOG: paths.log, FAKE_GH_ANSWERS: paths.answers,
      },
    });
    assert.deepEqual(readdirSync(paths.temporary), [], 'the script leaves no temporary file behind');
    const calls = readFileSync(paths.log, 'utf8').split('\n').filter(Boolean).map(line => JSON.parse(line));
    return { status, stdout, stderr, calls };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

test('the snapshot holds the state, the parent, every page of the lists and the value of each kind of field', () => {
  const field = (id, type, value) => ({ issue_field_id: id, data_type: type, value, node_id: 'dropped' });
  const result = run({
    [BASE]: { pages: [issue] },
    [`${BASE}/parent`]: { pages: [{ number: 3 }] },
    [`${BASE}/sub_issues`]: { pages: [[{ number: 8 }, { number: 9 }], [{ number: 10 }]] },
    [`${BASE}/dependencies/blocked_by`]: { pages: [[{ number: 4 }]] },
    [`${BASE}/dependencies/blocking`]: { pages: [[{ number: 11 }], [{ number: 12 }]] },
    [`${BASE}/relates_to`]: { pages: [[{ number: 5 }]] },
    [`${BASE}/issue-field-values`]: {
      pages: [
        [field(1, 'single_select', { id: 21, name: 'High' }), field(2, 'text', 'plain')],
        [field(3, 'number', 5), field(4, 'multi_select', [{ id: 22, name: 'a' }, { id: 23, name: 'b' }])],
      ],
    },
  });
  assert.equal(result.stderr, '');
  assert.equal(result.status, 0);
  assert.deepEqual(JSON.parse(result.stdout), {
    number: 7, node_id: 'I_7', id: 700, state: 'open', state_reason: null,
    status: { id: 1, name: 'Backlog' }, type: 'Task', parent: 3,
    sub_issues: [8, 9, 10], sub_issues_summary: { total: 3 },
    blocked_by: [4], blocking: [11, 12], issue_dependencies_summary: { blocked_by: 1 }, relates_to: [5],
    field_values: [
      { issue_field_id: 1, data_type: 'single_select', value: 'High' },
      { issue_field_id: 2, data_type: 'text', value: 'plain' },
      { issue_field_id: 3, data_type: 'number', value: 5 },
      { issue_field_id: 4, data_type: 'multi_select', value: ['a', 'b'] },
    ],
  });
});

test('an issue without a parent, a type and links has null and empty lists', () => {
  const result = run(alone);
  assert.equal(result.stderr, '');
  assert.equal(result.status, 0);
  const { parent, type, sub_issues, blocked_by, blocking, relates_to, field_values } = JSON.parse(result.stdout);
  assert.deepEqual({ parent, type, sub_issues, blocked_by, blocking, relates_to, field_values }, {
    parent: null, type: null, sub_issues: [], blocked_by: [], blocking: [], relates_to: [], field_values: [],
  });
});

test('every request only reads', () => {
  const { calls } = run(alone);
  assert.equal(calls.length, Object.keys(alone).length);
  for (const call of calls) {
    assert.equal(call[0], 'api');
    assert.deepEqual(call.filter(arg => /^(-X|--method|-f|-F|--field|--raw-field|--input)/.test(arg)), []);
  }
});

test('a request that fails stops the script with the reason of gh, and nothing is printed as the snapshot', () => {
  const serverError = '{"message":"Server Error","status":"500"}';
  const failures = Object.keys(alone).map(path => [path, serverError]);
  // Without a connection gh prints no body.
  for (const [path, body] of [...failures, [`${BASE}/parent`, '']]) {
    const result = run({ ...alone, [path]: { error: 'the request failed', body } });
    assert.notEqual(result.status, 0, `${path} ${body}`);
    assert.equal(result.stdout, '', path);
    assert.match(result.stderr, /^gh: the request failed$/m, `${path} ${body}`);
  }
});

test('a missing argument prints the usage and sends no request', () => {
  for (const args of [[], ['owner/repository']]) {
    const result = run(alone, args);
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, /usage: issue-snapshot\.sh OWNER\/REPO ISSUE_NUMBER/);
    assert.deepEqual(result.calls, []);
  }
});
