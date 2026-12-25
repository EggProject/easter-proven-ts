import { test } from 'node:test'
import assert from 'node:assert/strict'
import { constants } from 'node:buffer'
import { appendFileSync, chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, renameSync, rmSync, statSync, symlinkSync, truncateSync, utimesSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { tmpdir } from 'node:os'
import { basename, join } from 'node:path'

const script = fileURLToPath(new URL('../clean-inventory.mjs', import.meta.url))
const DAY_MS = 86_400_000
// An expression that searches for minutes fails its test, and leaves no process behind.
const LONGEST_RUN_MS = 60_000

const gitEnv = { GIT_AUTHOR_NAME: 't', GIT_AUTHOR_EMAIL: 't@example.invalid', GIT_COMMITTER_NAME: 't', GIT_COMMITTER_EMAIL: 't@example.invalid', GIT_CONFIG_GLOBAL: '/dev/null', GIT_CONFIG_NOSYSTEM: '1' }

// The calls of a test begin when the folders of its sandbox stand, so these are older than the calls. The worktrees, the
// branches, note.txt and the images of the sandbox, and what the test makes, are not. The calls are later than the sandbox by more than the rounding of a time to a millisecond, and
// earlier than the rest by more than the clock of a file system can be behind.
const ROUNDING_MS = 2
const FILE_CLOCK_DELAY_MS = 20
let callStart = null
function beginCalls() {
  callStart = Date.now() + ROUNDING_MS
  Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, FILE_CLOCK_DELAY_MS)
}

// A reflog and Docker hold whole seconds, so what a call makes there is dated at the first one after the start.
const firstSecond = () => Math.ceil(callStart / 1000) * 1000
function git(cwd, ...args) {
  const date = callStart === null ? {} : { GIT_COMMITTER_DATE: `@${firstSecond() / 1000} +0000` }
  const out = spawnSync('git', ['-C', cwd, ...args], { encoding: 'utf8', env: { ...process.env, ...gitEnv, ...date } })
  assert.equal(out.status, 0, out.stderr)
  return out.stdout
}

function which(name) {
  const out = spawnSync('/bin/sh', ['-c', 'command -v "$0"', name], { encoding: 'utf8' })
  return out.stdout.trim()
}

// A sandbox with a repository, three linked worktrees, a folder of entries and fake lsof and docker programs.
// docker's CreatedAt format, for a time given in milliseconds.
const dockerAt = ms => new Date(ms).toISOString().replace('T', ' ').slice(0, 19) + ' +0000 UTC'

function sandbox({ fakes = true } = {}) {
  callStart = null
  const root = realpathSync(mkdtempSync(join(tmpdir(), 'clean-inventory-test-')))
  const repo = join(root, 'repo')
  mkdirSync(repo)
  git(repo, 'init', '-q', '-b', 'main')
  writeFileSync(join(repo, 'a.txt'), 'a\n')
  git(repo, 'add', 'a.txt')
  git(repo, 'commit', '-q', '-m', 'init')
  mkdirSync(join(root, 'worktrees'))
  const wt = name => join(root, 'worktrees', name)
  const temp = join(root, 'temp')
  mkdirSync(join(temp, 'old-task.Ab12Cd'), { recursive: true })
  mkdirSync(join(temp, 'busy-task.Ef34Gh'))
  const old = (Date.now() - 10.5 * DAY_MS) / 1000
  utimesSync(join(temp, 'old-task.Ab12Cd'), old, old)

  beginCalls()
  git(repo, 'worktree', 'add', '-q', '-b', 'clean-branch', wt('clean'))
  git(repo, 'worktree', 'add', '-q', '-b', 'dirty-branch', wt('dirty'))
  git(repo, 'worktree', 'add', '-q', '-b', 'locked-branch', wt('locked'))
  git(repo, 'worktree', 'lock', '--reason', 'kept', wt('locked'))
  git(repo, 'branch', 'loose-branch')
  writeFileSync(join(wt('dirty'), 'a.txt'), 'changed\n')
  mkdirSync(join(wt('dirty'), 'sub'))
  writeFileSync(join(wt('dirty'), 'sub', 'new.txt'), 'new\n')
  writeFileSync(join(temp, 'note.txt'), 'x\n')

  const bin = join(root, 'bin')
  mkdirSync(bin)
  const lsofOut = join(root, 'lsof.txt')
  writeFileSync(lsofOut, ['p42', 'fcwd', 'n' + join(wt('dirty'), 'sub'), 'p7', 'fcwd', 'n' + join(temp, 'busy-task.Ef34Gh'), 'p8', 'fcwd', 'n' + wt('clean') + '-other', ''].join('\n'))
  const images = [{ ID: 'sha256:img1', CreatedAt: '2026-01-01 10:00:00 +0100 CET', Size: '3.99GB', Containers: '1', Repository: '<none>', Tag: '<none>' }]
  const tagged = [{ ID: 'sha256:img2', CreatedAt: dockerAt(firstSecond()), Size: '120MB', Containers: '0', Repository: 'own-build', Tag: 'ci' }]
  const containers = [
    { ID: 'c-running', Names: 'up', State: 'running', CreatedAt: 'x', Image: 'img' },
    { ID: 'c-created', Names: 'never', State: 'created', CreatedAt: dockerAt(firstSecond()), Image: 'sha256:img1' },
    { ID: 'c-exited', Names: 'done', State: 'exited', CreatedAt: 'z', Image: 'img' },
  ]
  const dockerImages = join(root, 'images.jsonl')
  const dockerTagged = join(root, 'tagged.jsonl')
  const dockerContainers = join(root, 'containers.jsonl')
  writeFileSync(dockerTagged, tagged.map(i => JSON.stringify(i)).join('\n') + '\n')
  writeFileSync(dockerImages, images.map(i => JSON.stringify(i)).join('\n') + '\n')
  writeFileSync(dockerContainers, containers.map(c => JSON.stringify(c)).join('\n') + '\n')
  const calls = join(root, 'calls.txt')
  if (fakes) {
    writeFileSync(join(bin, 'lsof'), '#!/bin/sh\necho "lsof $*" >> "$FAKE_CALLS"\n/bin/cat "$FAKE_LSOF"\n')
    writeFileSync(join(bin, 'docker'), '#!/bin/sh\necho "docker $*" >> "$FAKE_CALLS"\ncase "$*" in *dangling=true*) /bin/cat "$FAKE_IMAGES" ;; image*) /bin/cat "$FAKE_TAGGED" ;; *) /bin/cat "$FAKE_CONTAINERS" ;; esac\n')
    chmodSync(join(bin, 'lsof'), 0o755)
    chmodSync(join(bin, 'docker'), 0o755)
  }
  symlinkSync(process.execPath, join(bin, 'node'))
  // git runs for real in the throwaway repository, through a wrapper that records its arguments.
  writeFileSync(join(bin, 'git'), `#!/bin/sh\necho "git $*" >> "$FAKE_CALLS"\nexec '${which('git')}' "$@"\n`)
  chmodSync(join(bin, 'git'), 0o755)
  const env = { ...process.env, ...gitEnv, HOME: root, PATH: bin, FAKE_LSOF: lsofOut, FAKE_IMAGES: dockerImages, FAKE_TAGGED: dockerTagged, FAKE_CONTAINERS: dockerContainers, FAKE_CALLS: calls }
  const runInventory = (...args) => spawnSync(process.execPath, [script, ...args], { encoding: 'utf8', env, timeout: LONGEST_RUN_MS })
  return { root, repo, wt, temp, calls, env, runInventory, imageCreated: tagged[0].CreatedAt, cleanup: () => rmSync(root, { recursive: true, force: true }) }
}

test('help names every long option the script reads', () => {
  const out = spawnSync(process.execPath, [script, '--help'], { encoding: 'utf8' })
  assert.equal(out.status, 0)
  const source = readFileSync(script, 'utf8')
  const options = new Set([...source.matchAll(/'(--[a-z-]+)'/g)].map(m => m[1]).filter(o => !o.startsWith('--no-') && !['--all', '--filter', '--format', '--porcelain', '--untracked-files=all', '--git-common-dir', '--mode', '--date', '--reference', '--suffix', '--owner', '--group', '--reason', '--output', '--name', '--create', '--force-create', '--tag'].includes(o)))
  for (const option of options) assert.match(out.stdout, new RegExp('\\s' + option + '\\s'), option)
})

test('usage errors exit 2', () => {
  for (const args of [[], ['--repo'], ['--dir', '--json'], ['--bogus'], ['extra']]) {
    const out = spawnSync(process.execPath, [script, ...args], { encoding: 'utf8' })
    assert.equal(out.status, 2, args.join(' '))
    assert.match(out.stderr, /usage:/)
  }
})

test('lists linked worktrees with changes, lock and the processes working in them', t => {
  const box = sandbox()
  t.after(box.cleanup)
  const out = box.runInventory('--repo', box.repo, '--json')
  assert.equal(out.status, 0, out.stderr)
  const [report] = JSON.parse(out.stdout).repos
  const byPath = Object.fromEntries(report.worktrees.map(w => [w.path, w]))
  assert.deepEqual(Object.keys(byPath).sort(), [box.wt('clean'), box.wt('dirty'), box.wt('locked')].sort())
  assert.equal(byPath[box.wt('clean')].changes, 0)
  assert.deepEqual(byPath[box.wt('clean')].inUse, [], 'a sibling path with the same prefix is not inside')
  assert.equal(byPath[box.wt('dirty')].changes, 2)
  assert.deepEqual(byPath[box.wt('dirty')].inUse, [42])
  assert.equal(byPath[box.wt('dirty')].branch, 'dirty-branch')
  assert.equal(byPath[box.wt('locked')].locked, 'kept')
  const branches = Object.fromEntries(report.branches.map(b => [b.name, b.worktree]))
  assert.deepEqual(branches, { 'clean-branch': box.wt('clean'), 'dirty-branch': box.wt('dirty'), 'locked-branch': box.wt('locked'), 'loose-branch': null, main: box.repo })
})

test('lists folder entries with age and use, and a missing folder', t => {
  const box = sandbox()
  t.after(box.cleanup)
  const missing = join(box.root, 'nope')
  const out = box.runInventory('--dir', box.temp, '--dir', missing, '--json')
  assert.equal(out.status, 0, out.stderr)
  const [temp, gone] = JSON.parse(out.stdout).dirs
  const byName = Object.fromEntries(temp.entries.map(e => [e.path.slice(box.temp.length + 1), e]))
  assert.equal(byName['old-task.Ab12Cd'].ageDays, 10)
  assert.deepEqual(byName['old-task.Ab12Cd'].inUse, [])
  assert.deepEqual(byName['busy-task.Ef34Gh'].inUse, [7])
  assert.equal(byName['note.txt'].type, 'file')
  assert.equal(byName['note.txt'].inUse, null)
  assert.deepEqual(gone, { dir: missing, error: 'missing', entries: [] })
})

test('lists tagged and dangling images and only the containers that are not running', t => {
  const box = sandbox()
  t.after(box.cleanup)
  const out = box.runInventory('--docker', '--json')
  assert.equal(out.status, 0, out.stderr)
  const { docker } = JSON.parse(out.stdout)
  assert.equal(docker.available, true)
  assert.deepEqual(docker.images, [
    { id: 'sha256:img2', name: 'own-build:ci', dangling: false, created: box.imageCreated, size: '120MB', containers: '0' },
    { id: 'sha256:img1', name: null, dangling: true, created: '2026-01-01 10:00:00 +0100 CET', size: '3.99GB', containers: '1' },
  ])
  assert.deepEqual(docker.containers.map(c => [c.id, c.state]), [['c-created', 'created'], ['c-exited', 'exited']])
  const calls = readFileSync(box.calls, 'utf8')
  assert.match(calls, /^docker image ls --no-trunc --format json$/m)
  assert.match(calls, /docker image ls --filter dangling=true --no-trunc --format json/)
  assert.match(calls, /docker container ls --all --no-trunc --format json/)
  assert.doesNotMatch(calls, /\b(rm|prune)\b/)
})

test('without lsof and docker the use is unknown and docker is unavailable', t => {
  const box = sandbox({ fakes: false })
  t.after(box.cleanup)
  const out = box.runInventory('--repo', box.repo, '--dir', box.temp, '--docker', '--json')
  assert.equal(out.status, 0, out.stderr)
  const report = JSON.parse(out.stdout)
  assert.ok(report.repos[0].worktrees.every(w => w.inUse === null))
  assert.equal(report.dirs[0].entries.find(e => e.type === 'dir').inUse, null)
  assert.equal(report.docker.available, false)
  const textOut = box.runInventory('--repo', box.repo, '--docker')
  assert.match(textOut.stdout, /inUse=unknown/)
  assert.match(textOut.stdout, /docker: unavailable/)
})

test('--before names what is gone and what is new, and the listing changes nothing', t => {
  const box = sandbox()
  t.after(box.cleanup)
  const args = ['--repo', box.repo, '--dir', box.temp, '--docker']
  const first = box.runInventory(...args, '--json')
  assert.equal(first.status, 0, first.stderr)
  assert.equal(box.runInventory(...args, '--json').stdout, first.stdout, 'a second listing sees the same objects')
  const before = join(box.root, 'before.json')
  writeFileSync(before, first.stdout)
  git(box.repo, 'worktree', 'remove', box.wt('clean'))
  git(box.repo, 'branch', '-d', 'clean-branch')
  rmSync(join(box.temp, 'old-task.Ab12Cd'), { recursive: true })
  mkdirSync(join(box.temp, 'fresh.Zz99Yy'))
  const out = box.runInventory(...args, '--before', before)
  assert.equal(out.status, 0, out.stderr)
  const gone = out.stdout.split('gone since --before')[1].split('new since --before')[0]
  const added = out.stdout.split('new since --before')[1]
  assert.match(gone, /\(3\)/)
  assert.ok(gone.includes('worktree ' + box.wt('clean')))
  assert.ok(gone.includes('branch ' + box.repo + ' clean-branch'))
  assert.ok(gone.includes('entry ' + join(box.temp, 'old-task.Ab12Cd')))
  assert.match(added, /\(1\)/)
  assert.ok(added.includes('entry ' + join(box.temp, 'fresh.Zz99Yy')))
})

test('git status runs without optional locks, so it never takes index.lock in a worktree another session uses', t => {
  const box = sandbox()
  t.after(box.cleanup)
  const out = box.runInventory('--repo', box.repo, '--json')
  assert.equal(out.status, 0, out.stderr)
  const statusCalls = readFileSync(box.calls, 'utf8').split('\n').filter(line => / status /.test(line))
  assert.equal(statusCalls.length, 3)
  for (const call of statusCalls) assert.match(call, /^git --no-optional-locks -C /)
})

// Root reads a folder whatever its permissions are.
test('an entry or folder that cannot be read is listed with its error', { skip: process.getuid?.() === 0 && 'root can read it' }, t => {
  const box = sandbox()
  const shut = join(box.root, 'shut')
  const sealed = join(box.root, 'sealed')
  mkdirSync(join(shut, 'inner'), { recursive: true })
  mkdirSync(sealed)
  chmodSync(shut, 0o444)
  chmodSync(sealed, 0o000)
  t.after(() => { chmodSync(shut, 0o755); chmodSync(sealed, 0o755); box.cleanup() })
  const out = box.runInventory('--dir', shut, '--dir', sealed, '--json')
  assert.equal(out.status, 0, out.stderr)
  const [a, b] = JSON.parse(out.stdout).dirs
  assert.deepEqual(a, { dir: shut, entries: [{ path: join(shut, 'inner'), error: 'EACCES' }] })
  assert.deepEqual(b, { dir: sealed, error: 'EACCES', entries: [] })
  assert.match(box.runInventory('--dir', shut).stdout, /inner {2}error=EACCES/)
})

test('a listing that fails exits 1 with its message and no stack trace', t => {
  const box = sandbox()
  t.after(box.cleanup)
  for (const args of [['--repo', join(box.root, 'no-repo')], ['--dir', box.temp, '--before', join(box.root, 'no-before.json')]]) {
    const out = box.runInventory(...args)
    assert.equal(out.status, 1, args.join(' '))
    assert.doesNotMatch(out.stderr, /\n\s+at /)
    assert.notEqual(out.stderr.trim(), '')
  }
})

// A Claude Code transcript line pair: an assistant tool call and the user message with its result.
const startOfCalls = () => new Date(callStart).toISOString()
function toolLines(id, name, input, result = '', timestamp = startOfCalls(), isError = false, ended = timestamp === startOfCalls() ? new Date().toISOString() : timestamp) {
  return [
    JSON.stringify({ type: 'assistant', timestamp, message: { role: 'assistant', content: [{ type: 'tool_use', id, name, input }] } }),
    // The result comes when the test writes the transcript, after the fixture objects were made.
    JSON.stringify({ type: 'user', timestamp: ended, message: { role: 'user', content: [{ type: 'tool_result', tool_use_id: id, content: result, ...(isError ? { is_error: true } : {}) }] } }),
  ]
}


test('a transcript marks what its tool calls created, and nothing it only read or deleted', () => {
  const s = sandbox()
  try {
    const transcript = join(s.root, 'session.jsonl')
    mkdirSync(join(s.temp, 'new-task.Zz11Yy'))
    writeFileSync(transcript, [
      ...toolLines('t1', 'Bash', { command: `mktemp -d ${s.temp}/new-task.XXXXXX` }, `${s.temp}/new-task.Zz11Yy\n`),
      ...toolLines('t8', 'Bash', { command: `mktemp -d ${s.temp}/old-task.XXXXXX` }, `${s.temp}/old-task.Ab12Cd\n`, new Date(Date.now() + 3_600_000).toISOString()),
      ...toolLines('t2', 'Bash', { command: `ls -la ${s.temp}/busy-task.Ef34Gh && echo done` }, 'x'),
      ...toolLines('t3', 'Bash', { command: `git -C ${s.repo} worktree add -b clean-branch ${s.wt('clean')}` }, ''),
      ...toolLines('t4', 'Bash', { command: `git -C ${s.repo} branch -d loose-branch` }, ''),
      ...toolLines('t5', 'Bash', { command: 'docker build -t own-build:ci . && docker run --name never sha256:img1' }, ''),
      ...toolLines('t6', 'Bash', { command: `echo note > ${s.temp}/note.txt.bak` }, ''),
      ...toolLines('t7', 'Bash', { command: `echo x > ${s.temp}/busy-task.Ef34Gh/inner.txt && mkdir -p ${s.temp}/busy-task.Ef34Gh/sub` }, ''),
    ].join('\n') + '\n')
    const sub = join(s.root, 'session', 'subagents')
    mkdirSync(sub, { recursive: true })
    writeFileSync(join(sub, 'agent-1.jsonl'), toolLines('u1', 'Write', { file_path: `${s.temp}/note.txt`, content: 'x' }).join('\n') + '\n')
    const out = s.runInventory('--repo', s.repo, '--dir', s.temp, '--docker', '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    const report = JSON.parse(out.stdout)
    const own = Object.fromEntries(report.dirs[0].entries.map(e => [e.path.split('/').pop(), Boolean(e.own)]))
    // The call that names old-task was made an hour after its birth, so it did not make it.
    assert.deepEqual(own, { 'busy-task.Ef34Gh': false, 'new-task.Zz11Yy': true, 'note.txt': true, 'old-task.Ab12Cd': false })
    const wts = Object.fromEntries(report.repos[0].worktrees.map(w => [w.path.split('/').pop(), Boolean(w.own)]))
    // The call was written before the fixture made the worktree and its result came after, which is
    // how a call that made it looks.
    assert.deepEqual(wts, { clean: true, dirty: false, locked: false })
    const brs = Object.fromEntries(report.repos[0].branches.map(b => [b.name, Boolean(b.own)]))
    assert.equal(brs['clean-branch'], true)
    assert.equal(brs['loose-branch'], false, 'git branch -d is no record')
    assert.equal(brs['dirty-branch'], false)
    assert.equal(report.docker.images.find(i => i.name === 'own-build:ci').own !== null, true)
    assert.equal(report.docker.images.find(i => i.dangling).own, null)
    assert.equal(report.docker.containers.find(c => c.name === 'never').own !== null, true)
    assert.equal(report.docker.containers.find(c => c.name === 'done').own, null)
    assert.deepEqual(report.transcripts, [transcript, join(sub, 'agent-1.jsonl')])
    const textOut = s.runInventory('--dir', s.temp, '--transcript', transcript)
    assert.match(textOut.stdout, /new-task\.Zz11Yy {2}type=dir ageDays=0 inUse=no own=yes/)
    assert.match(textOut.stdout, /^own by record \(2\)$/m)
    assert.match(textOut.stdout, /record: mktemp -d .*new-task\.XXXXXX -> .*new-task\.Zz11Yy/)
  } finally { s.cleanup() }
})

test('--session finds the transcript under ~/.claude/projects, and the session folder is own', () => {
  const s = sandbox()
  try {
    const id = '1234abcd-0000-4000-8000-00000000abcd'
    const home = join(s.root, 'home')
    mkdirSync(join(home, '.claude', 'projects', 'proj'), { recursive: true })
    writeFileSync(join(home, '.claude', 'projects', 'proj', `${id}.jsonl`), '')
    // The harness scratchpad is in the system temp folder; a folder of the same shape elsewhere is not it.
    const systemTemp = join(s.root, 'system-temp')
    const scratch = join(systemTemp, `claude-${process.getuid()}`, 'proj', id, 'scratchpad')
    mkdirSync(join(scratch, 'made-here'), { recursive: true })
    const lookalike = join(s.root, `claude-${process.getuid()}`, 'proj', id, 'scratchpad')
    mkdirSync(join(lookalike, 'not-mine'), { recursive: true })
    const env = { ...process.env, PATH: process.env.PATH, HOME: home, TMPDIR: systemTemp, CLAUDE_CODE_SESSION_ID: id }
    const run = (...args) => spawnSync(process.execPath, [script, ...args], { encoding: 'utf8', env })
    const out = run('--dir', scratch, '--dir', s.temp, '--dir', lookalike, '--session', 'current', '--json')
    assert.equal(out.status, 0, out.stderr)
    const report = JSON.parse(out.stdout)
    assert.equal(report.dirs[0].entries[0].own.record, `a munkamenet saját mappája (${id}/scratchpad)`)
    assert.equal(report.dirs[2].entries[0].own, null, 'not in the system temp folder')
    assert.ok(report.dirs[1].entries.every(e => e.own === null))
    const missing = run('--dir', s.temp, '--session', 'no-such-session')
    assert.equal(missing.status, 1)
    assert.match(missing.stderr, /no transcript for session no-such-session/)
    const plain = run('--dir', s.temp)
    assert.doesNotMatch(plain.stdout, /own=/)
    const config = join(s.root, 'config')
    mkdirSync(join(config, 'projects', 'other'), { recursive: true })
    writeFileSync(join(config, 'projects', 'other', 'cfg-session.jsonl'), '')
    const relocated = spawnSync(process.execPath, [script, '--dir', s.temp, '--session', 'cfg-session', '--json'], { encoding: 'utf8', env: { ...env, CLAUDE_CONFIG_DIR: config } })
    assert.equal(relocated.status, 0, relocated.stderr)
    assert.deepEqual(JSON.parse(relocated.stdout).transcripts, [join(config, 'projects', 'other', 'cfg-session.jsonl')])
  } finally { s.cleanup() }
})

test('a path that only starts like an entry is no record for it', () => {
  const s = sandbox()
  try {
    const transcript = join(s.root, 't.jsonl')
    writeFileSync(transcript, toolLines('t1', 'Bash', { command: `mkdir ${s.temp}/old-task.Ab12Cd2` }).join('\n') + '\n')
    const out = s.runInventory('--dir', s.temp, '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.ok(JSON.parse(out.stdout).dirs[0].entries.every(e => e.own === null))
  } finally { s.cleanup() }
})

test('mktemp counts by an output line that is exactly the path, read from the shell row a REPL script made', () => {
  const s = sandbox()
  try {
    for (const name of ['proof.Q1w2E3', 'proof.Z9y8X7', 'inner.V1v2V3', 'echoed.E1e2E3']) mkdirSync(join(s.temp, name))
    const transcript = join(s.root, 't.jsonl')
    const hourAgo = new Date(Date.now() - 3_600_000).toISOString()
    const event = `<event kind="repl-eval" eval="1"><result>${s.temp}/proof.Q1w2E3</result></event>`
    writeFileSync(transcript, [
      // The script's own output names the path, but a script is no shell row.
      ...toolLines('t1', 'REPL', { code: `const d = await $\`mktemp -d ${s.temp}/proof.XXXXXX\`.text()` }, '(dispatched #1)'),
      ...toolLines('p1', 'Poll', {}, event),
      // A shell call inside a REPL script: an empty result whose output is in toolUseResult.stdout, and
      // the same call written again later without a timestamp.
      JSON.stringify({ type: 'assistant', isVirtual: true, timestamp: new Date().toISOString(), message: { role: 'assistant', content: [{ type: 'tool_use', id: 'v1', name: 'Bash', input: { command: `mktemp -d '${s.temp}'/inner.XXXXXX` } }] } }),
      JSON.stringify({ type: 'user', timestamp: new Date().toISOString(), toolUseResult: { stdout: `${s.temp}/inner.V1v2V3` }, message: { role: 'user', content: [{ type: 'tool_result', tool_use_id: 'v1', content: '', is_error: false }] } }),
      JSON.stringify({ type: 'assistant', message: { role: 'assistant', content: [{ type: 'tool_use', id: 'v1', name: 'Bash', input: { command: `mktemp -d '${s.temp}'/inner.XXXXXX` } }] } }),
      // Only a path under the folder is printed, so the folder is not shown to be the one made.
      ...toolLines('t2', 'Bash', { command: `mktemp -d ${s.temp}/proof.XXXXXX && touch ${s.temp}/proof.Z9y8X7/child` }, `${s.temp}/proof.Z9y8X7/child`),
      // Words after echo are no command.
      ...toolLines('t3', 'Bash', { command: `echo mkdir ${s.temp}/echoed.E1e2E3` }, `mkdir ${s.temp}/echoed.E1e2E3`),
      ...toolLines('t4', 'Bash', { command: `mktemp -d ${s.temp}/old-task.XXXXXX` }, `${s.temp}/old-task.Ab12Cd`, hourAgo),
      // A malformed row is skipped.
      ...toolLines('t5', 'Write', { file_path: 42 }),
    ].join('\n') + '\n')
    const out = s.runInventory('--dir', s.temp, '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    const own = Object.fromEntries(JSON.parse(out.stdout).dirs[0].entries.map(e => [e.path.split('/').pop(), Boolean(e.own)]))
    assert.equal(own['inner.V1v2V3'], true, 'toolUseResult.stdout holds the output')
    assert.equal(own['proof.Q1w2E3'], false, 'a REPL script is read for literal JavaScript writes only')
    assert.equal(own['proof.Z9y8X7'], false, 'only a path under it was printed')
    assert.equal(own['echoed.E1e2E3'], false, 'echo mkdir runs no mkdir')
    assert.equal(own['old-task.Ab12Cd'], false, 'made before the call, so not by it')
  } finally { s.cleanup() }
})

// The entries of the given folders marked as own when each [command, output] is one call of the transcript, and make()
// makes what the calls make: all of it is born while every call runs. The calls begin after everything that stands in
// the sandbox by then.
function ownEntries(s, make, commands, folders) {
  beginCalls()
  make()
  const transcript = join(s.root, 't.jsonl')
  writeFileSync(transcript, commands.flatMap(([command, output], i) => toolLines(`t${i}`, 'Bash', { command }, output)).join('\n') + '\n')
  const out = s.runInventory(...folders.flatMap(folder => ['--dir', folder]), '--transcript', transcript, '--json')
  assert.equal(out.status, 0, out.stderr)
  return JSON.parse(out.stdout).dirs.flatMap(({ entries }) => entries).filter(e => e.own).map(e => e.path)
}

// The same for calls that make the named folders in the temp folder of the sandbox.
const marked = (s, names, commands) => ownEntries(s, () => { for (const name of names) mkdirSync(join(s.temp, name)) }, commands, [s.temp]).map(path => basename(path)).sort()

test('a path in a variable counts when the call sets the variable once, to a literal text', () => {
  const s = sandbox()
  try {
    const own = ['kept.A1b2C3', 'folder.D4e5F6', 'plain', 'braced', 'nested', 'after', 'quoted', 'named', 'unread', 'written', 'text']
    const unknown = ['inherited', 'changed', 'perhaps', 'maybe', 'looped', 'inside', 'stored', 'command', 'continued', 'single', 'escaped', 'direct', '`pwd`.A1b2C3', 'grouped', 'closed', 'sum', 'uses']
    assert.deepEqual(marked(s, [...own, ...unknown], [
      [`D=$(mktemp -d "${s.temp}/kept.XXXXXX"); echo $D`, `${s.temp}/kept.A1b2C3`],
      [`T=${s.temp}\nD="$(mktemp -d "$T/folder.XXXXXX")"\necho "$D"`, `${s.temp}/folder.D4e5F6`],
      [`W=${s.temp}/plain; mkdir $W`],
      [`T="${s.temp}"; mkdir "\${T}/braced"`],
      [`T=${s.temp}; W=$T/nested; mkdir $W`],
      // A cd inside $( ) does not change the folder of the later commands.
      [`cd ${s.temp}; D=$(cd /); mkdir after`],
      // Nothing is known in a block or behind one.
      [`cd ${s.temp}; { D=$(cd /); mkdir grouped; }`],
      [`for i in 1 2; do echo $i; done; case x in x) echo x ;; esac; echo \`date\` a-if for.txt; T=${s.temp}; mkdir $T/closed`],
      // Block words in a quote, a comment or after a backslash open nothing.
      [`echo "it's (if" \\( 'case "' # don't {\nT=${s.temp}; mkdir $T/quoted`],
      // Another name that ends in T, a text $T= and a here-document set nothing.
      [`XT=/elsewhere; T=${s.temp}; echo "$T=" undefined=1; mkdir $T/named`],
      [`T=${s.temp}; echo > $T/written`],
      [`T=${s.temp}; cat <<EOF\nT=/elsewhere; eval x\nEOF\nmkdir $T/unread`],
      // A path or a text behind the name changes nothing. The script knows no calculation and no <<<.
      [`T=${s.temp}; echo "\${T}/x" "\${T%/}" \${T[0]}; mkdir $T/text`],
      [`T=${s.temp}; echo $((1+2)); mkdir $T/sum`],
      [`T=${s.temp}; echo <<< $T; mkdir $T/uses`],
      // The value is unknown: not set by the call, set again to an output, by a command that may not have run, or by a loop.
      ['mkdir $T/inherited'],
      [`T=${s.temp}; T=$(cat folder); mkdir $T/changed`],
      [`T=${s.temp}; test -d x && T=/elsewhere; mkdir $T/perhaps`],
      [`test -d x && T=${s.temp}; mkdir $T/maybe`],
      [`T=${s.temp}; for T in /a /b; do mkdir $T/looped; done; mkdir $T/looped`],
      // An assignment before a command holds for that command alone, and one after a && may not have run.
      [`T=${s.temp} true; mkdir $T/command`],
      [`test -d x &&\nT=${s.temp}; mkdir $T/continued`],
      // A name in single quotes or after a backslash is text.
      [`T=${s.temp}; mkdir '$T/single'`],
      [`T=${s.temp}; mkdir \\$T/escaped`],
      // The output of a command in ` ` is no literal text, in a variable or in the path itself.
      ['T=`pwd`; mktemp -d $T.XXXXXX', `${s.temp}/\`pwd\`.A1b2C3`],
      [`cd ${s.temp}; mkdir \`pwd\`/../direct`],
      [`cd /; D=$(cd ${s.temp}); mkdir inside`],
      [`cd /; { D=$(cd ${s.temp}); mkdir inside; }`],
      // The stored words of an echo are no command, also when a later command follows inside $( ) or ` `.
      [`D=$(echo mkdir ${s.temp}/stored ; true)`],
      [`D=\`echo mkdir ${s.temp}/stored ; true\``],
    ]), own.sort())
  } finally { s.cleanup() }
})

test('a variable is unknown when another command of the call can set it', () => {
  const s = sandbox()
  try {
    const setters = {
      append: 'T+=/other', read: 'read -r T < file', unset: 'unset T', select: 'select T in /a /b; do break; done',
      printf: 'printf -v T %s /other', joined: 'printf -vT %s /other', getopts: 'getopts a T', mapfile: 'mapfile -t T < file',
      readarray: 'readarray T < file', eval: 'eval "$(cat file)"', source: 'source ./settings', dot: '. ./settings',
      then: 'if true; then . ./settings; fi', do: 'for i in 1; do . ./settings; done', else: 'if false; then true; else . ./settings; fi',
      elif: 'if false; then true; elif . ./settings; then true; fi', if: 'if . ./settings; then true; fi', while: 'while . ./settings; do break; done',
      until: 'until . ./settings; do true; done', group: '{ . ./settings; }', pattern: 'case x in x) . ./settings ;; esac', backslash: '\\. ./settings',
      element: 'T[0]=/other', reference: 'typeset -n r=T; r=/other', attached: 'read -raT < file',
    }
    // The variable is a number at the end of the path, or an empty text before it.
    const numbers = {
      increment: '((n++))', before: '((++n))', decrement: '((n--))', assigned: '((n = n + 1))', product: '((n *= 2))', remainder: '((m = 5%n++))',
      argument: 'echo $((n++))', let: 'let n++', letText: 'let "n = 1"',
      bracket: 'echo $[n++]', offset: 'echo ${HOME:n++}', index: 'echo ${m[n++]}', compared: '[[ n++ -eq 0 ]]',
      shifted: '((m = 1 <<n++))', document: 'cat <<EOF\n$(( (1+(2)) + n++ ))\nEOF\ntrue',
    }
    const empty = { default: ': ${T:=/other}', always: ': ${T::=/other}' }
    const names = Object.keys(setters)
    const counted = Object.keys(numbers)
    assert.deepEqual(marked(s, [...names, ...counted.map(name => `${name}0`), ...Object.keys(empty), 'control', 'number0', 'empty'], [
      ...names.map(name => [`T=${s.temp}; ${setters[name]}; mkdir "$T/${name}"`]),
      ...counted.map(name => [`n=0; ${numbers[name]}; mkdir ${s.temp}/${name}$n`]),
      ...Object.keys(empty).map(name => [`T=""; ${empty[name]}; mkdir "$T${s.temp}/${name}"`]),
      [`T=${s.temp}; printf '%s' "$T"; mkdir "$T/control"`],
      [`n=0; echo $n; mkdir ${s.temp}/number$n`],
      [`T=""; mkdir "$T${s.temp}/empty"`],
    ]), ['control', 'empty', 'number0'])
  } finally { s.cleanup() }
})

test('a folder with the name of the variable, in its own value or in another path, is no second place that sets it', () => {
  const s = sandbox()
  try {
    s.temp = join(s.root, 'T')
    mkdirSync(s.temp)
    const calls = {
      last: n => `T=${s.temp}; mkdir $T/${n}`, 'last-double': n => `T="${s.temp}" && mkdir "$T/${n}"`, 'last-single': n => `T='${s.temp}' # note\nmkdir $T/${n}`,
      middle: n => `T=${s.temp}/${n}; mkdir $T`, 'middle-double': n => `T="${s.temp}/${n}"; mkdir $T`, 'middle-single': n => `T='${s.temp}/${n}'; mkdir $T`,
      twice: n => `T=${s.temp}/T; mkdir $T/../${n}`, elsewhere: n => `T=""; mkdir "$T${s.temp}/${n}"`, hidden: n => `T=${s.temp}; ls ${s.temp}/.hidden; mkdir $T/${n}`,
      sum: n => `T=${s.temp}; echo 1+2; ls ${s.temp}/other; mkdir $T/${n}`,
    }
    mkdirSync(join(s.temp, 'T'))
    const stored = 'stored.A1b2C3'
    assert.deepEqual(marked(s, [...Object.keys(calls), stored], [
      ...Object.entries(calls).map(([name, command]) => [command(name)]),
      [`T=$(mktemp -d ${s.temp}/stored.XXXXXX); echo $T`, `${s.temp}/${stored}`],
    ]), [...Object.keys(calls), stored].sort())
  } finally { s.cleanup() }
})

test('a name beside the slash of a division is a place that can set the variable', () => {
  const s = sandbox()
  try {
    // Each of them changes n in bash or in zsh.
    const divisions = {
      increment: '((a/n++))', let: 'let a/n++', letText: 'let "a/n++"', quoted: 'let a/n"++"', backslash: 'let a/n\\+\\+', operator: 'o=++; let a/n$o',
      spaced: '((a/n ++))', line: '((a/n\n++))', lineAssigned: '((b=a/n\n++))', element: '((a/n[0]++))', compared: '[[ a/n++ -eq 0 ]]',
      index: 'echo ${m[a/n++]}', offset: 'echo ${HOME:a/n++}', bracket: 'echo $[a/n++]', sum: 'echo $((a/n++))', before: '((++n/2))', beforeText: 'let "--n/a"',
      // Bash 3.2, the /bin/bash of macOS, takes the n of a/n/=2 as the target of the assignment.
      divided: '((a/n/=2))', dividedText: 'let "a/n/=2"', dividedQuoted: 'let a/n/"=2"', dividedSingle: "let a/n/'=2'", dividedEscaped: "let a/n/$'=2'",
      dividedBackslash: 'let a/n/\\=2', dividedOperator: "o='=2'; let a/n/$o", dividedOutput: 'let a/n/$(echo =2)', dividedBacktick: 'let a/n/`echo =2`', dividedBraces: 'let a/n/{=2,1}', dividedJoined: '((a/n/\\\n=2))',
      // The word behind a << goes on over a joined line.
      shift: '((a/n<<=2\\\n/x))', shiftAssigned: '((x=a/n<<=2\\\n/x))', shiftName: '((a/n<<=x\\\n/x))', shiftTwice: '((x/n\\\n<<=x\\\n/x))', shiftIndex: 'echo ${m[a/n<<=2\\\n/x]}',
      shiftElement: 'm[x/n<<=2\\\n/2/x]=1', shiftBracket: 'echo $[x/n<<=2\\\n/x<<=2]', shiftLoop: 'for ((;a/n<<=2\\\n/x<<=2;)); do break; done',
      // The assigned name is xn, and the ++ on the next line changes n.
      longerName: '((xn=a/n\n++))',
    }
    // These only read n, but the script knows neither a let nor a ((.
    const reads = { division: '((b = a/n/2))', name: 'let b=a/n/a' }
    const all = { ...divisions, ...reads, control: 'echo a/n' }
    assert.deepEqual(marked(s, [...Object.keys(all).map(name => `${name}1`), 'list'], [
      ...Object.entries(all).map(([name, command]) => [`a=8; b=0; n=1; ${command}; mkdir ${s.temp}/${name}$n`]),
      // The value of a list is no text, also when its first line ends like a folder with the name.
      [`n=(1/n\n++); mkdir ${s.temp}/$n/../../list`],
    ]), ['control1'])
  } finally { s.cleanup() }
})

// Marks the folders of the given calls, one call for each name, and expects exactly the names of own.
function assertOwn(s, own, others) {
  const all = { ...own, ...others }
  assert.deepEqual(marked(s, Object.keys(all), Object.entries(all).map(([name, command]) => [command(name)])), Object.keys(own).sort())
}

test('a name in the text that the shell evaluates counts, also where the script leaves the text out', () => {
  const s = sandbox()
  try {
    const call = command => name => `n=1; ${command}\nmkdir ${s.temp}/${name.slice(0, -1)}$n`
    const calls = commands => Object.fromEntries(Object.entries(commands).map(([name, command]) => [`${name}1`, call(command)]))
    // Each of them changes n in bash or in zsh, can hold a change of it, or is a form that the script does not know.
    const changes = {
      comment: '((m = #a, n++))', 'comment-sum': 'echo $((m = #a, n++))', 'comment-bracket': 'echo $[ #a, n++ ]', 'comment-element': 'm[ #a, n++ ]=1', 'comment-nested': '(( (1+(2)) + #a, n++ ))',
      word: '((m=1<<"2 + n++"))', 'word-bracket': 'echo $[1<<"2 + n++"]', lines: '((m=1<<2))\nn=7\n2', eval: '((m=1<<2))\neval "$x"\n2',
      // These change nothing, but a calculation, a block and a <<\E are not written down in the script.
      'note-after': 'echo $((1+2)) ${m[1]} # n++', 'note-group': '( true # n\n)', 'note-nested': '( (true # n\n) )', backslash: 'cat <<\\E\n${m[n++]}\nE',
      body: 'cat <<E\n$[n++]\nE', 'body-sum': 'cat <<-E\n\t$((n++))\n\tE', 'body-index': 'cat <<E\n${m[n++]}\nE', 'body-name': 'cat <<E\n$m[n++]\nE', 'body-offset': 'cat <<E\n${HOME:n++:1}\nE',
      'body-default': 'cat <<E\n${n:=7}\nE', 'body-joined': 'cat <<E\\\nF\n$[n++]\nEF', 'body-line': 'cat <<E\n$[\\\nn++]\nE', element: ': ${n[0]:=7}',
    }
    // No shell evaluates the name in these.
    const reads = {
      note: '# n and $n, eval', 'note-test': '[ -d x ] # n', plain: 'cat <<E\nn=7 $n $(true)\nE',
      single: "cat <<'E'\n$((n++)) ${n:=7} source\nE", double: 'cat <<"E"\n$[n++]\nE', before: 'cat <<E\nn ${x}\nE',
    }
    // The name of the variable goes over two lines.
    const split = name => `xy=1; cat <<E\n$[x\\\ny++]\nE\nmkdir ${s.temp}/${name.slice(0, -1)}$xy`
    assertOwn(s, calls(reads), { ...calls(changes), split1: split })
  } finally { s.cleanup() }
})

test('the word behind a << always counts, and a here-document or a comment does unless no shell can evaluate it', () => {
  const s = sandbox()
  try {
    const call = command => name => `n=1; ${command}; mkdir ${s.temp}/${name.slice(0, -1)}$n`
    const line = command => name => `n=1; ${command}\nmkdir ${s.temp}/${name.slice(0, -1)}$n`
    const calls = (make, commands) => Object.fromEntries(Object.entries(commands).map(([name, command]) => [`${name}1`, make(command)]))
    // No bracket, quote or joined line before the << hides that its word is a part of an arithmetic.
    const words = {
      'sum-joined': 'echo $(\\\n(1<<n++))', 'arithmetic-joined': '(\\\n(m=1<<n++))', closed: 'echo ]; echo $[1<<n++]', class: 'echo x | sed s/[^]]//; echo $[1<<n++]', pattern: 'case ] in ]) echo $[1<<n++];; esac',
      subscript: 'echo "${m["1<<n++"]}"', offset: 'echo "${HOME:"1<<n++"}"',
    }
    // The part of the text left out goes over several lines, or hides a part of the call behind it.
    const lines = {
      'text-closed': 'echo ]; echo $[1<<2]\nn=5\n2]', 'text-quoted': 'echo $[ "]", 1<<2 ]\nn=5\n2', 'text-default': 'echo ${m:-"a"\n#n}', 'text-class': 'echo x | sed s/[^]]//; (\\\n(m=1<<2))\nn=5\n2',
      'text-index': 'echo ${m[$[1]+(1<<2)]}\nn=5\n2)]}', 'text-loop': 'for ((;m<1<<2;)); do break; done\nn=5\n2',
      // These change nothing, but hold a form that the script does not know.
      'document-group': "(cat <<'E')\nn=5\nE", 'document-class': "[[ $x == [a-z] ]]; cat <<'E'\nn=5 $((n++))\nE", 'document-joined': "cat << \\\n 'E'\n\nn=5\nE",
      number: 'let m=36\\\n#n,n++', 'number-output': 'let m=$(echo 36)#n,n++', output: 'echo $(true)#b; n=5', backtick: 'echo `true # x`; n=5', glob: '[[ a == (#i)A ]]; n=5', 'joined-comment': '((m = #a, n\\\n++))',
      ended: 'echo $(cat <<E); true\nn=5\nE', 'ended-backtick': 'echo `cat <<E`; true\nn=5\nE', 'ended-later': "echo $(cat <<'E'\nx\n)\nn=5\nE", printed: "let \"$(cat <<'E'\nn=5\nE\n)\"",
      // For zsh these change n in a here-document too.
      'body-joined': 'true <<E\n$\\\n[n++]\nE', 'body-arguments': 'true <<E\n$@[n++]\nE',
    }
    // The name of the variable goes over two lines of a comment in an arithmetic.
    const split = name => `xy=1; ((m = #a, x\\\ny++))\nmkdir ${s.temp}/${name.slice(0, -1)}$xy`
    const reads = {
      'note-brackets': '[ "$x" = "${m[1]}" ]; echo ${x#a} # n', 'document-note': "# it's $((\ncat <<'E'\nn=5\nE",
      'note-class': 'echo x | sed "s/[^a]//" # n', 'note-single': "[ 'a' = 'b' ]; true # n", 'note-operator': 'true;# n', 'note-plain': 'echo ${x} "$(true)" # n',
      'document-document': "cat <<'E'\n$((\nE\ncat <<'E'\nn=5\nE", 'document-name': 'cat <<E\n${x} n=5\nE',
    }
    assertOwn(s, calls(line, reads), { ...calls(call, words), ...calls(line, lines), split1: split })
  } finally { s.cleanup() }
})

test('the value of a variable that the shell sets by itself is unknown', () => {
  const s = sandbox()
  try {
    // From the manuals of bash and zsh and from the lists of both shells.
    const shell = `_ 1 2x BASH BASHOPTS BASHPID BASH_ARGC BASH_ARGV0 BASH_COMMAND BASH_REMATCH BASH_SUBSHELL COLUMNS COMPREPLY COMP_CWORD COPROC COPROC_PID WORKER_PID DIRSTACK EPOCHREALTIME EPOCHSECONDS EUID FUNCNAME
      GLOBSORT GROUPS HISTCMD HISTFILE HISTSIZE HOME HOSTNAME HOSTTYPE IFS LINENO LINES MACHTYPE MAILCHECK MAPFILE OLDPWD OPTARG OPTERR OPTIND OSTYPE PATH PIPESTATUS POSIXLY_CORRECT PPID PROMPT_COMMAND PS1 PS4 PWD RANDOM
      READLINE_LINE REPLY SECONDS SHELL SHELLOPTS SHLVL SRANDOM TERM TMOUT UID
      ARGC BAUD CDPATH CPUTYPE DIRSTACKSIZE EGID ERRNO FIGNORE FPATH FUNCNEST GID HISTCHARS HOST KEYBOARD_HACK KEYTIMEOUT LISTMAX LOGCHECK LOGNAME MAILPATH MANPATH MATCH MBEGIN MEND MODULE_PATH NULLCMD
      PROMPT PROMPT2 PSVAR READNULLCMD RPROMPT RPS1 SAVEHIST SPROMPT TIMEFMT TMPPREFIX TRY_BLOCK_ERROR TRY_BLOCK_INTERRUPT TTY TTYIDLE USERNAME VENDOR WATCH WATCHFMT WORDCHARS ZLE_LINE_ABORTED ZPCRE_OP
      ARGV0 REPORTMEMORY REPORTTIME ZSH_ARGZERO ZSH_NAME ZSH_SUBSHELL aliases argv builtins cdpath commands dirstack dis_aliases epochtime errnos fignore fpath funcfiletrace funcsourcetrace funcstack functions functions_source functrace
      galiases histchars history historywords jobdirs jobstates jobtexts keymaps langinfo mailpath manpath mapfile match mbegin mend module_path modules nameddirs options parameters patchars path pipestatus
      prompt psvar reply reswords saliases signals status sysparams termcap terminfo userdirs usergroups watch widgets zcurses_colors zle_bracketed_paste zsh_eval_context zsh_scheduled_events`.split(/\s+/)
    const free = ['T', 'W', 'D', 'S', 'R', 'n', 'x1', 'd_1', 'dir', 'worktree', 'folder', 'WT', 'OUT', 'BASE', 'REPO', 'TMP', 'TMPDIR', 'SCRATCH', 'PATHS', 'my_path', 'SHELL_DIR', 'state', 'replies']
    // Some of the names differ only in upper and lower case, so the folders are numbered.
    const calls = (kind, names) => Object.fromEntries(names.map((name, i) => [`${kind}-${i}`, folder => `${name}=${s.temp}; mkdir "\${${name}}/${folder}"`]))
    assertOwn(s, calls('free', free), {
      ...calls('shell', shell),
      run5: () => `OPTIND=5; getopts a v; mkdir ${s.temp}/run$OPTIND`,
      read: n => `REPLY=${n}; read < file; mkdir -p "${s.temp}/$REPLY"`,
      cd: n => `OLDPWD=${s.temp}; cd /elsewhere; cd /; mkdir $OLDPWD/${n}`,
    })
  } finally { s.cleanup() }
})

test('a ~ is the home folder only where a shell expands it', () => {
  const s = sandbox()
  try {
    // The home folder of the sandbox is its root, so ~/temp is the listed folder.
    assertOwn(s, {
      bare: n => `mkdir ~/temp/${n}`, assigned: n => `W=~/temp/${n}; mkdir $W`, 'assigned-quoted': n => `W=~/temp; mkdir "$W/${n}"`, folder: n => `cd ~/temp && mkdir ${n}`,
      home: n => `cd ~; mkdir temp/${n}`, redirected: n => `echo >~/temp/${n}`, part: n => `mkdir ~/"temp/${n}"`, second: n => `mkdir /elsewhere ~/temp/${n}`,
    }, {
      double: n => `mkdir "~/temp/${n}"`, single: n => `mkdir '~/temp/${n}'`, value: n => `W="~/temp/${n}"; mkdir $W`, 'value-single': n => `W='~/temp'; mkdir $W/${n}`, command: n => `D=$(mkdir "~/temp/${n}")`,
      escaped: n => `mkdir \\~/temp/${n}`, half: n => `mkdir ~"/temp/${n}"`, 'cd-quoted': n => `cd "~/temp"; mkdir ${n}`, other: n => `mkdir ~other/../temp/${n}`, inner: n => `D="$(mkdir " ~/temp/${n} ")"`,
      // The ~ stands in quotes, also behind a space.
      'space-alone': n => `cd "${s.temp}"; mkdir " ~/temp/${n}"`, 'space-single': n => `mkdir '/a'/' ~/temp/${n}'`, 'space-mixed': n => `echo "a ~/temp/${n}" > ' ~/temp/${n} '`,
      // The call can set the home folder itself.
      moved: n => `HOME=/elsewhere; mkdir ~/temp/${n}`, exported: n => `export HOME=/elsewhere; mkdir ~/temp/${n}`, sourced: n => `. ./settings; mkdir ~/temp/${n}`,
    })
  } finally { s.cleanup() }
})

test('a ~ behind a space in quotes, and one inside a word, is text', () => {
  const s = sandbox()
  const { root } = s
  try {
    // The folder that a wrong home folder in the place of the ~ would name.
    const assertText = (folder, calls) => {
      s.temp = `${root}/${folder}${root}/temp`
      mkdirSync(s.temp, { recursive: true })
      assertOwn(s, { whole: n => `mkdir "${s.temp}/${n}"` }, calls)
    }
    assertText('a/ ', { double: n => `mkdir "${root}/a"/" ~/temp/${n}"`, single: n => `mkdir '${root}/a'/' ~/temp/${n}'` })
    assertText('b', { word: n => `mkdir ${root}/b~/temp/${n}` })
  } finally { s.cleanup() }
})

test('only a command eval, source or . takes the value from every variable, not one of these words as an argument', () => {
  const s = sandbox()
  try {
    // The home folder of the sandbox is its root, and T is the listed folder.
    const make = n => `mkdir ~/temp/${n}`
    const both = command => n => `T=${s.temp}; ${command}; mkdir $T/${n}`
    const home = command => n => `${command}; ${make(n)}`
    const words = {
      behind: 'echo source', second: 'grep -rn eval .', quoted: 'git commit -m "read the source of eval"', shell: "bash -c 'eval x; . ./settings'", part: 'touch /elsewhere/x-source.a source.txt eval/x', option: 'npm run --silent source',
      assigned: 'X="a b" grep eval x', test: '[ "$x" = eval ]', dot: 'find . -name x', output: 'x=$(ls -A . | wc -l)', folder: 'cd .', inside: 'x=$(grep source x)',
    }
    const commands = {
      eval: 'eval "$x"', source: 'source ./settings', dot: '. ./settings', builtin: 'builtin eval "$x"', command: 'command . ./settings', twice: 'command builtin source ./settings', option: 'command -p eval "$x"', time: 'time eval "$x"', noglob: 'noglob eval "$x"',
      assigned: 'X=1 eval "$x"', spaced: 'X="a b" . ./settings', output: 'X="$(true)" eval "$x"', outputs: 'X="$(true; true)" eval "$x"', redirected: '>/dev/null eval "$x"', escaped: '\\eval "$x"', quoted: "'eval' \"$x\"", empty: '$x eval "$y"',
      then: 'if true; then eval "$x"; fi', not: '! . ./settings', group: '{ source ./settings; }', body: 'f() { eval "$x"; }; f', test: 'if [[ 1 == 1 ]] eval "$x"', list: 'for x (1) eval "$x"', repeat: 'repeat 1 eval "$x"',
      trap: "trap 'eval \"$x\"' DEBUG", 'trap-second': "trap 'true && eval \"$x\"' DEBUG", 'trap-dot': "trap '. ./settings' DEBUG", 'trap-builtin': "builtin trap 'source ./settings' DEBUG", emulate: 'emulate sh -c \'eval "$x"\'', mapfile: 'mapfile -C eval -c 1 x < file', readarray: 'readarray -C eval -c 1 x < file', 'trap-escaped': "\\trap 'eval \"$x\"' DEBUG", foreach: 'foreach x (1) eval "$x"; end', alias: "alias e='source ./settings'\ne",
      // These change nothing, but the script knows no time, no loop, no command with a backslash and no function.
      timed: 'time grep source x', looped: 'for x in eval source; do true; done', 'other-escaped': '\\grep -rn source .', 'other-beside': 'f() { true; }; f x-source source.txt eval/x',
      // A command that runs the words it is given, and a command whose name is a value.
      runner: 'run() { "$@"; }; run eval "$x"', keyword: 'function run { "$@"; }; run source ./settings', words: 'set -- source ./settings; "$@"', value: 'x=eval; $x "$y"', 'runner-trap': "run () { trap \"$1\" DEBUG; }; run 'eval \"$x\"'", 'keyword-trap': "function run { trap \"$1\" DEBUG; }; run 'source ./settings'",
      arithmetic: '((m=1<<2))\neval "$x"\n2\ntrue', 'arithmetic-dot': '((m=1<<2))\nif true; then . ./settings; fi\n2\ntrue',
    }
    const named = (kind, make, calls) => Object.fromEntries(Object.entries(calls).map(([name, command]) => [`${kind}-${name}`, make(command)]))
    assertOwn(s, { ...named('word', both, words), ...named('home', home, words), itself: n => `mkdir -p ~/temp/${n} && echo source`, 'x-source.A1b2C3': make }, {
      ...named('run', both, commands), ...named('run-home', home, commands),
      // They change the variable for the commands behind them in the same $( ).
      inside: n => `T=${s.temp}; D=$(eval "$x"; mkdir $T/${n} ; true)`, 'inside-dot': n => `T=${s.temp}; D=$(. ./settings; mkdir $T/${n} ; true)`, 'inside-backtick': n => `T=${s.temp}; D=\`builtin eval "$x"; mkdir $T/${n} ; true\``, 'inside-word': n => `T=${s.temp}; echo \`eval "$x"; mkdir $T/${n} ; true\``,
    })
  } finally { s.cleanup() }
})

test('nothing is known of a call that ends in a quote or a bracket, because no shell runs it to its end', () => {
  const s = sandbox()
  try {
    const call = end => n => `mkdir ${s.temp}/${n}; echo ${end}`
    assertOwn(s, { closed: call('"a" \'b\' $(true) `true`') }, { double: call('"a'), single: call("'a"), output: call('$(true'), backtick: call('`true') })
  } finally { s.cleanup() }
})

test('a variable is replaced only by a plain text, and only where every shell reads that variable', () => {
  const s = sandbox()
  try {
    assertOwn(s, {
      signs: n => `T=${s.temp}/../temp; mkdir $T/${n}`,
      quoted: n => `T=${s.temp}; mkdir "$T/${n}" 'other'`, 'ifs-value': n => `T=${s.temp}; echo "$IFS"; mkdir $T/${n}`, braces: n => `T=${s.root}/te; mkdir \${T}mp/${n}`, text: n => `T=${s.temp}; cat <<E\nIFS=/\nE\nmkdir $T/${n}`,
    }, {
      // A read can set every variable, so it is a form that the script does not know, with an IFS or without one.
      prefix: n => `T=${s.temp}; IFS= read -r x < file; mkdir $T/${n}`, loop: n => `T=${s.temp}; while IFS=: read x; do true; done; mkdir $T/${n}`, 'ifs-quoted': n => `T=${s.temp}; IFS=$'\\n' read -r x < file; IFS=" ," read -r x < file; mkdir $T/${n}`,
      // Bash splits an unquoted value at a space, and with an IFS at each of its characters.
      space: n => `T="${s.temp}/${n} b"; mkdir $T`, ifs: n => `IFS=-; T=${s.temp}/${n}; mkdir $T`, 'ifs-export': n => `export IFS=/; T=${s.temp}/${n}; mkdir $T`, 'ifs-both': n => `IFS=/ X=1; T=${s.temp}/${n}; mkdir $T`,
      redirection: n => `T='>${s.temp}/${n}'; echo $T`, quote: n => `T='"'; mkdir "${s.temp}/$T${n}"`,
      // An IFS is changed like every other variable.
      'ifs-added': n => `IFS+=-; T=${s.temp}/${n}; mkdir $T`, 'ifs-read': n => `read IFS < file; T=${s.temp}/${n}; mkdir $T`, 'ifs-printf': n => `printf -v IFS -; T=${s.temp}/${n}; mkdir $T`, 'ifs-option': n => `printf -vIFS -; T=${s.temp}/${n}; mkdir $T`, 'ifs-default': n => `unset IFS; T=${s.temp}/${n}; mkdir $T`,
      'ifs-spaced': n => `IFS="x -"; T=${s.temp}/${n}; mkdir $T`, 'ifs-redirected': n => `IFS=- >/dev/null; T=${s.temp}/${n}; mkdir $T`, 'ifs-again': n => `IFS=- read IFS < file; T=${s.temp}/${n}; mkdir $T`, command: n => `T= ${s.temp}; mkdir $T/${n}`,
      // The $T is text in single quotes, although a ' in double quotes stands before it.
      apostrophe: n => `T=${s.temp}; mkdir "/it's" '$T/${n}'`, substitution: n => `T=${s.temp}; D="$(mkdir '$T/${n}')"`,
      // For zsh a subscript, a modifier and a longer name.
      subscript: n => `T=${s.temp}; mkdir $T[1]/../temp/${n}`, modifier: n => `T=${s.temp}; mkdir $T:h/../temp/${n}`, longer: n => `T=${s.temp}; mkdir $T\u00e9/../temp/${n}`,
    })
  } finally { s.cleanup() }
})

test('the words of a $( ) or ` `, and a word that a shell reads otherwise, are no paths', () => {
  const s = sandbox()
  try {
    assertOwn(s, {
      before: n => `echo $(true a b) > ${s.temp}/${n}`,
    }, {
      // The words in the place of the $( ) or ` ` can be an option that takes the next word as its value.
      behind: n => `mkdir $(true a b) ${s.temp}/${n}`, 'behind-backtick': n => `mkdir \`true a b\` ${s.temp}/${n}`,
      // A word behind a << that goes on over a joined line is not read.
      'blanks-joined': n => `cat << \\\n E\na\nE\nmkdir ${s.temp}/${n}`, 'joined-body': n => `cat <<E\\\nF\nE\nEF\nmkdir ${s.temp}/${n}`,
      output: n => `touch $(basename ${s.temp}/${n} .txt)`, backtick: n => `touch \`basename ${s.temp}/${n} .txt\``, nested: n => `touch $(basename $(basename x y) ${s.temp}/${n} .txt)`,
      // The script reads no word with a backslash between its quotes.
      'word-escaped': n => `cat <<"a\\$"'\\E'\nx\na$\\E\nmkdir ${s.temp}/${n}`,
      // The word ends the here-document only as a shell reads it.
      'word-joined': n => `cat <<'\\\nE'\nE\nmkdir ${s.temp}/${n}`, 'word-single': n => `cat <<'\\E'\nE\nmkdir ${s.temp}/${n}`, 'word-double': n => `cat <<"\\E"\nE\nmkdir ${s.temp}/${n}`, 'word-lines': n => `cat <<'a\nE'\na\nE\nmkdir ${s.temp}/${n}`,
      'output-quoted': n => `touch "$(basename " a ${s.temp}/${n} "b")"`, 'output-joined': n => `mkdir "$(printf '' "a ${s.temp}/${n} ")q"`, 'body-joined': n => `cat <<E\\\nF\na\\\nEF\nmkdir ${s.temp}/${n}\nEF`,
      // The word of the here-document goes on over the joined line.
      document: n => `mkdir ${s.temp}<<E\\\n/${n}\nE/${n}`, 'escaped-end': n => `mkdir ${s.temp}/${n}\\ `, 'escaped-value': n => `T=${s.temp}/${n}\\ ; mkdir $T`, 'last-backslash': n => `mkdir ${s.temp}/${n}\\`,
      // A shell makes the folders ab, a and b of these, not the listed ones.
      'a\\b': n => `mkdir ${s.temp}/${n}`, '{a,b}': n => `mkdir ${s.temp}/${n}`, 'a<b': n => `mkdir ${s.temp}/${n}`, 'a>b': n => `mkdir ${s.temp}/${n}`,
    })
  } finally { s.cleanup() }
})

test('the folder is unknown after a cd that can go elsewhere than its text says', () => {
  const s = sandbox()
  try {
    mkdirSync(join(s.temp, '-'))
    assertOwn(s, {
      relative: n => `cd ${s.root}; cd temp; mkdir ${n}`, inner: n => `cd ${s.temp}; D=$(cd /; pwd); mkdir ${n}`, 'inner-pipe': n => `cd ${s.temp}; D=$( cd / && pwd); mkdir ${n}`, path: n => `cd ${s.temp}; ls /cd/x cd.txt a-cd; mkdir ${n}`, later: n => `cd ${s.temp}; mkdir ${n}; eval "$x"; cd /`, 'later-error': n => `cd ${s.temp}; mkdir ${n}; {>&-`, output: n => `cd ${s.temp} 2>/dev/null; mkdir ${n}`, 'output-first': n => `cd / ; cd 2>/dev/null ${s.temp}; mkdir ${n}`,
    }, {
      // The folder is right, but the word cd stands at a place where the script follows none.
      word: n => `cd ${s.temp}; echo cd /; mkdir ${n}`, quoted: n => `cd ${s.temp}; bash -c "cd /"; mkdir ${n}`, 'word-behind': n => `echo pushd; cd ${s.temp}; mkdir ${n}`,
      // The folder is right, but another form than a plain cd stands before the use.
      builtin: n => `cd /; builtin cd ${s.temp}; mkdir ${n}`, 'after-eval': n => `eval "cd /"; cd ${s.temp}; mkdir ${n}`, 'escaped-to': n => `cd /; \\cd ${s.temp}; mkdir ${n}`, pushed: n => `cd /; pushd ${s.temp}; mkdir ${n}`, trapped: n => `cd ${s.temp}; trap 'rm file' EXIT; mkdir ${n}`, whole: n => `CDPATH=/elsewhere; cd ${s.temp}; mkdir ${n}`,
      back: n => `cd ${s.temp}; cd -; cd ..; mkdir ${n}`, 'back-name': n => `cd ${s.temp}; cd -; mkdir ../${n}`, option: n => `cd ${s.temp}; cd -P /; cd ..; mkdir ${n}`, stack: n => `cd ${s.temp}; pushd +1; cd ..; mkdir ${n}`,
      // Only zsh knows chdir, noglob and nocorrect, command cd is a program for it, and env and sudo change no folder of the call.
      ...Object.fromEntries(['chdir', 'env cd', 'sudo cd', 'command cd', 'nohup cd', 'noglob cd', 'nocorrect cd', 'time cd', 'repeat 1 cd', '>/dev/null cd', "trap 'true && cd /elsewhere' DEBUG; echo", 'if [[ 1 == 1 ]] cd', 'run() { "$@"; }; run cd'].flatMap((cd, i) => [[`to-${i}`, n => `cd /; ${cd} ${s.temp}; mkdir ${n}`], [`from-${i}`, n => `cd ${s.temp}; ${cd} /; mkdir ${n}`]])), 'builtin-away': n => `cd ${s.temp}; builtin cd /; mkdir ${n}`, escaped: n => `cd ${s.temp}; \\cd /; mkdir ${n}`,
      // Outside the certain text a cd gives no path at all.
      'output-unknown': n => `eval :; cd / > ${s.temp}/${n}`,
      'zsh-name': n => `cd ${s.temp}; chdir /; mkdir ${n}`, eval: n => `cd ${s.temp}; eval "cd /"; mkdir ${n}`, sourced: n => `cd ${s.temp}; source ./settings; mkdir ${n}`, dot: n => `cd ${s.temp}; if true; then . ./settings; fi; mkdir ${n}`,
      searched: n => `cd ${s.root}; CDPATH=/elsewhere; cd temp; mkdir ${n}`, 'searched-list': n => `cd ${s.root}; cdpath=(/elsewhere); cd temp; mkdir ${n}`,
    })
  } finally { s.cleanup() }
})

test('a variable and the folder of a cd are unknown behind a form that the script does not know', () => {
  const s = sandbox()
  try {
    mkdirSync(join(s.temp, 'other'))
    const five = `"$(printf '\\156=5')"` // n=5, so that no n stands in the call
    // Each of them changes n in bash or in zsh, or its text hides a change of it.
    const values = {
      'escaped-separator': 'echo $((1+1)); find . -exec true {} \\;# ; n=5\ntrue', 'escaped-blank': 'echo \\ \\\n#b; n=5\ntrue', shift: 'echo $((1<<2 +\n((1 +\n2\n)) + 1<<3 +\nn++ +\n3\n))', 'joined-tabs': 'cat <<\\\n-E\nE\nn=5\n-E\ntrue',
      braces: `{eval,${five}}`, repeated: `k=1; repeat k eval ${five}`, 'joined-word': `if true; th\\\nen eval ${five}; fi`, alias: `shopt -s expand_aliases; alias r=command\nr eval ${five}`, style: `zstyle -e x y 'eval ${five}'; zstyle -s x y z`,
      calculated: 'read m <<\'E\'\nn++\nE\nlet "$m"', flags: 'read -r x <<\'E\'\n$((n++))\nE\n: ${(e)x}', exported: 'while read l; do export "$l"; done <<E\nn=5\nE\ntrue', 'quoted-source': 'sou"rce" ./settings', 'redirected-source': '2>/dev/null . ./settings',
      'printed-option': 'printf "-vn" 5', 'printed-count': 'printf "a%n" n', 'printed-count-single': "printf 'a%n' n", 'only-redirection': '2>&1', 'document-lines': 'cat <<E "a\nb"\nn=5\nE\ntrue', quote: 'echo "$(cat <<"E")"; true\n${n}\n]\n"\nE\ntrue # " ; n=5\ntrue', 'exported-behind': "export Q='`' n=5", 'exported-bracket': 'export Q=$(echo ")") n=5', 'exported-program': 'n=5 X=1 export n',
      program: 'S="eval n=5;"; $S/x', 'tested-name': "[ -v 'm[n++]' ]", 'printed-sum': "printf '%d' n++", 'printed-escaped': "printf '\\\\%d' n++", 'printed-escaped-double': 'printf "\\\\%d" n++', 'summed-value': 'o=n++; echo $(($o))', 'failed-sum': 'case $((08)) in x) true ;; esac; n=5\ntrue', compared: '[[ n=5 -eq 5 ]]', 'timed-value': 'time n=5',
      'failed-export': 'n=5; export n=1 >/none/x', element: 'echo $n[n++]', default: 'echo ${n:=5}', loop: 'for n in 5; do true; done', added: 'n+=5', unset: 'unset n', 'two-documents': 'cat <<A <<B\nA\nn=5\nB\nn=7\nB\ntrue',
      'backtick-single': "echo `echo 'a'`", 'backtick-double': 'echo `echo "a"`',
      // The name does not stand beside an operator here, so only the forms can tell.
      'separator-read': 'echo \\;# ; read n <<< 5\ntrue', 'blank-read': 'echo \\ \\\n#b; read n <<< 5\ntrue', 'word-read': 'echo "a"#b; read n <<< 5\ntrue', 'printed-parts': "o=+; printf '%d' n$o$o", 'terminal-parts': 'o=+; [ -t "n$o$o" ]', 'broken-parts': 'o=+; for i in 1; do break n$o$o; done', 'continued-parts': 'o=+; for i in 1; do continue n$o$o; done', 'calculated-parts': 'p=n; o=+; echo $(($p$o$o))',
    }
    const folders = {
      'quoted-cd': 'c"d" /', 'braces-cd': '{cd,/}', 'prefixed-cd': 'X=`true` cd /', function: 'f() { cd /; }; f', sum: '((m=1<<2))\ncd /\n2\ntrue', 'separator-cd': 'echo \\;# ; cd /\ntrue', 'home-cd': 'cd>/dev/null', 'numbered-cd': 'cd other 2', 'printed-cd': 'cd $(echo /)',
      'program-cd': 'S="cd /;"; $S/x', 'hidden-cd': "S=$(printf 'c%s /' d); $S/.", 'failed-cd': 'cd / 2>/none/x', 'loop-cd': 'for x in 1; do cd /; done',
    }
    // The first cd of these goes nowhere, so the second one leaves another folder.
    const missing = { 'missing-folder': 'cd none; cd ..', 'missing-file': 'cd list.txt; cd ..', 'missing-output': 'cd / >/dev/null; cd none 2>/dev/null; cd ..' }
    writeFileSync(join(s.temp, 'list.txt'), '')
    const calls = (commands, make) => Object.fromEntries(Object.entries(commands).map(([name, command]) => make(name, command)))
    assertOwn(s, { control1: () => `n=1; true; mkdir ${s.temp}/control$n`, controlled: n => `cd ${s.temp}; true; mkdir ${n}` }, {
      ...calls(values, (name, command) => [`${name}1`, () => `n=1; ${command}; mkdir ${s.temp}/${name}$n`]),
      ...calls(folders, (name, command) => [name, n => `cd ${s.temp}; ${command}; mkdir ${n}`]),
      ...calls(missing, (name, command) => [name, n => `cd ${s.temp}; ${command}; mkdir temp/${n}`]),
      ...calls(missing, (name, command) => [`${name}-here`, n => `cd ${s.temp}; ${command}; mkdir ${n}`]),
      // The here-document has no end.
      'document-open': n => `cd ${s.temp}; cat <<E; mkdir ${n}`,
      'failed-to': n => `cd /; cd ${s.temp} 2>/none/x; mkdir ${n}`, 'numbered-to': n => `cd /; cd ${s.temp} 2; mkdir ${n}`, blank: n => `cd ${s.temp}; mkdir \${X##a ${n} b}`, '~nobody': n => `cd ${s.temp}; mkdir ${n}`,
      ...calls(missing, (name, command) => [`${name}-inside`, n => `cd ${s.temp}; ${command.replace('cd ..', `cd ${s.temp}/none; cd ..`)}; mkdir ${n}`]),
    })
  } finally { s.cleanup() }
})

test('a variable and the folder of a cd stay known behind every form that both shells read the same way', () => {
  const s = sandbox()
  try {
    const forms = {
      program: '$T/build.sh a', 'quoted-program': '"${T}/build.sh" a', exported: 'export X=1', 'exported-names': 'export X=1 Y Z=$T', set: 'set -euo pipefail; set +e', waited: 'wait $!; wait', tested: '[ -d "$T" ] && [ "$(ls | wc -l)" = 0 ]; true', piped: 'npm test 2>&1 | tail -5',
      printed: "printf '%s\\n' \"$T\" a",
      document: "cat <<'E'\n$(( ` n=1\nE\ncat <<-E\n\tn $T $(echo a)\n\tE\ntrue", comment: "true # it's (\ntrue", 'comment-first': "true\n# it's (\ntrue", joined: 'echo a \\\n  b', 'joined-comment': "echo a \\\n#it's (\ntrue", prefixed: 'X=/elsewhere true', redirected: 'npm test >/dev/null 2>&1', written: 'npm test >log 2>errors <list', output: 'X=$(echo "a $(echo ")")")', text: 'echo ${X:-1} ${T##*/} ${#T} ${#1} ${1:-x} ${X//a} $? "$@"',
    }
    // Whether a command in them or behind them ran depends on too much, or they can end the call without a failure.
    const unknown = {
      timed: 'time npm test', background: 'npm test & wait $!', either: 'npm test || true', negated: '! false', group: '{ echo a; }', parentheses: '( echo a )', tested: 'if [ -d "$T" ]; then echo x; fi', loop: 'for x in 1 2; do echo $x; done',
      condition: 'while false; do echo x; done', chosen: 'case x in x) echo a ;; esac', sum: 'echo $((1+2))', text: 'cat <<< a', both: 'npm test &>log 3>&1', digits: 'npm test 12>log', 'first-digit': '3>/dev/null npm test', forced: 'npm test >! log', end: 'exit 0', return: 'return 0', break: 'break', 'end-assigned': 'A=1 exit 0', 'end-timed': 'time exit 0',
    }
    const calls = (kind, make, commands = forms) => Object.fromEntries(Object.entries(commands).map(([name, command]) => [`${kind}-${name}`, make(command)]))
    assertOwn(s, {
      ...calls('value', command => n => `T=${s.temp}; ${command}; mkdir $T/${n}`), ...calls('folder', command => n => `T=/elsewhere; cd ${s.temp}; ${command}; mkdir ${n}`),
      exported: n => `export T=${s.temp}; mkdir $T/${n}`, 'exported-two': n => `export X=$(echo ")") T=${s.temp}; mkdir $T/${n}`, chained: n => `cd /elsewhere; cd ${s.temp} && mkdir ${n}`, later: n => `T=${s.temp}; mkdir $T/${n}; eval "$x"`,
      'later-cd': n => `cd ${s.temp}; mkdir ${n}; cd / || true`, 'stored-error': n => `T=${s.temp}; X=$(E=$x date); mkdir $T/${n}`,
    }, {
      ...calls('no-value', command => n => `T=${s.temp}; ${command}; mkdir $T/${n}`, unknown), ...calls('no-folder', command => n => `cd ${s.temp}; ${command}; mkdir ${n}`, unknown),
      'export-failed': n => `export T=${s.temp} >/none/f; mkdir $T/${n}; true`, 'value-failed': n => `T=${s.temp} >/none/f; mkdir $T/${n}; true`,
      control: () => 'mkdir /elsewhere/control', last: n => `T=/elsewhere; T=${s.temp}; mkdir $T/${n}`, 'last-exported': n => `T=/elsewhere; export T=${s.temp}; mkdir $T/${n}`,
    })
  } finally { s.cleanup() }
})

test('a value that the call replaces is never the old one', () => {
  const s = sandbox()
  try {
    // Each of them sets n a second time.
    const again = {
      piped: 'n=$(basename $(ls -d /elsewhere/b | head -1))', counted: "n=$(grep -c ')' /etc/hosts)", 'counted-quoted': 'n="$(grep -c "x)" /etc/hosts)"', program: `n=$(node -p 'JSON.parse(JSON.stringify({"version": "new"})).version')`,
      pattern: 'case x in (x) n=2;; esac', 'pattern-word': 'case x in\nif) n=3 ;;\nx) n=2 ;;\nfi) echo ;;\nesac',
      // zsh calculates what stands behind these.
      terminal: '[ -t n++ ]', 'terminal-test': 'test -t n++', broken: 'for i in 1; do break n++; done', continued: 'for i in 1; do continue n++; done',
      posix: 'POSIXLY_CORRECT=1; n=2 :', backticks: "echo `echo '`; n=2; echo `echo '`",
    }
    // Behind a wrong ${ } bash goes on in the next line, so the second value is not set.
    const failed = { length: 'echo ${#n:-x}', number: 'echo ${1x}', element: 'echo ${1[0]}', pattern: 'echo ${n/}', chosen: 'case $((08)) in x) true ;; esac' }
    const call = Object.fromEntries(Object.entries(again).map(([name, command]) => [`${name}1`, () => `n=1; ${command}; mkdir ${s.temp}/${name}$n`]))
    assertOwn(s, { control1: () => `n=1; echo "$(ls | head -1)"; mkdir ${s.temp}/control$n` }, {
      ...call, ...Object.fromEntries(Object.keys(failed).map(name => [`failed-${name}2`, () => `n=1\n${failed[name]}; n=2\nmkdir ${s.temp}/failed-${name}$n`])),
      ...Object.fromEntries(Object.keys(failed).map(name => [`once-${name}2`, () => `true\n${failed[name]}; n=2\nmkdir ${s.temp}/once-${name}$n`])),
      folder: n => `T=${s.temp}; T=$(dirname "$(ls -d /elsewhere/b/ | head -1)"); mkdir $T/${n}`,
    })
  } finally { s.cleanup() }
})

test('an export reads every one of its words before it sets a variable', () => {
  const s = sandbox()
  try {
    assertOwn(s, {
      'both-exported': n => `export T=${s.temp} U=/elsewhere; mkdir $T/${n}`, 'exported-later': n => `export T=${s.temp}; export X=1 U=$T/${n}; mkdir $U`,
    }, {
      'same-export': n => `export T=${s.temp} U=$T/${n}; mkdir $U`, 'same-export-quoted': n => `export T=${s.temp} "U=$T/${n}"; mkdir $U`, 'third-word': n => `export T=${s.temp} X=1 U=\${T}/${n}; mkdir $U`,
    })
  } finally { s.cleanup() }
})

test('a variable is unknown when its name stands at a second place that looks like a change of it', () => {
  const s = sandbox()
  try {
    const call = text => name => `n=1; echo ${text}; mkdir ${s.temp}/${name.slice(0, -1)}$n`
    const calls = texts => Object.fromEntries(Object.entries(texts).map(([name, text]) => [`${name}1`, call(text)]))
    assertOwn(s, calls({ name: 'n "n"', value: '"$n=" "$n++"', folder: '/n/ x/n /n', longer: 'nn=2 n2=1 xn++', option: '-n --name' }), calls({
      assigned: 'n=2', added: '"n += 2"', shifted: '"n <<= 2"', stored: '"n:=2"', after: 'n++', 'after-less': 'n--', before: '++n', 'before-less': '--n', loop: '"for n in 2"', choice: '"select n in 2"', printed: '-vn', comment: 'a # n=2\ntrue',
    }))
  } finally { s.cleanup() }
})

test('nothing is known behind a command that the two readers of the script see differently', () => {
  const s = sandbox()
  try {
    const call = command => name => `n=1; ${command}; mkdir ${s.temp}/${name.slice(0, -1)}$n`
    const folder = command => name => `cd ${s.temp}; ${command}; mkdir ${name}`
    assertOwn(s, { same1: call('echo $(true; echo a) b') }, {
      start1: call('case x in (x) true ;; esac'), end1: call('echo $(for i in 1; do echo a; done) b'),
      changed: folder('case x in (x) cd /elsewhere;; esac'),
    })
  } finally { s.cleanup() }
})

test('no part of a $( ) or of a word with other quotes is a path, whatever hides where it ends', () => {
  const s = sandbox()
  try {
    const path = n => `${s.temp}/${n}`
    const commands = {
      echo: n => `mkdir "$(echo "a)" ${path(n)} )"`, sed: n => `mkdir "$(sed "s/)//" ${s.temp}/list ${path(n)})"`, folder: n => `mkdir -p "$(sed -n "s/^dir) //p" config ${path(n)} )/out"`,
      basename: n => `touch "$(basename "a)b" ${path(n)} )"`, log: n => `mkdir "$(git log --format="%s (#1))" ${path(n)} )"`, escaped: n => `mkdir "$(echo "\\")" ${path(n)} )"`,
      lines: n => `mkdir "$(cat a "b)" ${path(n)}\n)"`, levels: n => `mkdir "$(echo "$(echo "$(echo "$(echo d)" ${path(n)} )" )" )"`, bare: n => `mkdir $(echo ")" ${path(n)} )`,
      single: n => `mkdir "$(echo 'a)' ${path(n)} )"`, comment: n => `mkdir "$(echo a # )\necho ${path(n)} )"`, chosen: n => `mkdir "$(case x in x) echo ${path(n)} ;; esac)"`, backtick: n => `mkdir "\`echo ")" ${path(n)} \`"`,
      copy: n => `cp "$(echo "a)" b )" ${path(n)}`, clone: n => `git clone "$(echo "a)" ${path(n)} )"`, assigned: n => `T="$(echo "a)" ${path(n)} )"; mkdir $T`,
      process: n => `mkdir x$$'a\\' 'q ${path(n)} q' 'z\\'`, dollar: n => `mkdir x$'a\\' ${path(n)} b\\'c'`,
    }
    assertOwn(s, { words: n => `mkdir "${s.temp}/a b" '${s.temp}'/${n}`, output: n => `X=$(mkdir ${path(n)})` }, {
      ...commands, ...Object.fromEntries(Object.entries(commands).map(([name, command]) => [`${name}-later`, n => `eval "$x"; ${command(n)}`])),
    })
  } finally { s.cleanup() }
})

test('a << in a calculation is no here-document, and behind an unusual word of one nothing is known', () => {
  const s = sandbox()
  try {
    const calls = commands => Object.fromEntries(Object.entries(commands).map(([name, command]) => [name, n => `${command}\nmkdir ${s.temp}/${n}`]))
    assertOwn(s, calls({ plain: 'cat <<E\nexit 0\nE', single: "cat <<'E F'\nexit 0\nE F", double: 'cat <<"E"\nexit 0\nE', backslash: 'cat <<\\E\nexit 0\nE' }), {
      ...calls({
        sum: ': $((1 <<\\\n2))\nexit 0\n2', arithmetic: '(( a = 1 <<\\\n2 ))\nexit 0\n2', bracket: 'echo $[ 1 <<\\\n2 ]\nexit 0\n2', 'sum-plain': ': $((1 <<2))\nexit 0\n2', 'arithmetic-joined': '(\\\n(a=1<<2))\nexit 0\n2',
        'single-double': `cat <<'a'"b"\nexit 0\nab`, 'double-plain': 'cat <<"a"b\nexit 0\nab', dollar: "cat <<$'E'\nexit 0\n$E", variable: 'cat <<"$x"\nexit 0\n$x', output: 'cat <<`E`\nexit 0\n`E`',
      }),
      quotes: n => `cat <<"a'b"c'd'\nab"cd'\nmkdir ${s.temp}/${n}\na'bcd\necho \\'`,
    })
  } finally { s.cleanup() }
})

test('a joined line hides no second place that sets a variable, and no cd', () => {
  const s = sandbox()
  try {
    const values = { loop: 'for \\\nn in 5 6; do :; done', 'loop-name': 'for xn\\\nm in 5; do :; done; for n in 5; do :; done', assigned: 'n\\\n=5', keyword: 'fo\\\nr n in 5; do :; done', option: 'printf -\\\nvn 5', operator: 'let n+\\\n+', text: "echo 'n\\\n=5'" }
    const folders = { word: 'c\\\nd /', behind: 'cd \\\n/', output: 'X=$(true) c\\\nd /', 'text-cd': "echo 'c\\\nd /'" }
    const calls = (commands, make) => Object.fromEntries(Object.entries(commands).map(([name, command]) => make(name, command)))
    assertOwn(s, { joined1: () => `n=1; echo \\\na; mkdir ${s.temp}/joined$n` }, {
      ...calls(values, (name, command) => [`${name}1`, () => `n=1; ${command}; mkdir ${s.temp}/${name}$n`]), ...calls(folders, (name, command) => [name, n => `cd ${s.temp}; ${command}; mkdir ${n}`]),
    })
  } finally { s.cleanup() }
})

test('a command counts only when a pipe, an || or the text behind it hides no failure', () => {
  const s = sandbox()
  try {
    const calls = commands => Object.fromEntries(Object.entries(commands).map(([name, command]) => [name, () => `T=${s.temp}; ${command}`]))
    assertOwn(s, calls({ left: 'mkdir $T/left 2>&1 | cat', right: 'true | mkdir $T/right', call: 'set -e; true; mkdir $T/call' }), calls({
      'empty-block': 'false && mkdir $T/empty-block; { }', either: 'mkdir $T/either || true', 'strict-output': 'set -u; cat $x > $T/strict-output | cat',
      user: 'mkdir $T/user ~none/x | cat', program: 'mkdir $T/program =none | cat', strict: 'set -u; mkdir $T/strict $x | cat', skipped: 'false && mkdir $T/skipped | cat; true', output: 'X=$(set -e; false; mkdir $T/output); true',
    }))
  } finally { s.cleanup() }
})

test('a command that a shell may not run, because of a redirection or a pattern in it, is no record', () => {
  const s = sandbox()
  try {
    const calls = commands => Object.fromEntries(Object.entries(commands).map(([name, command]) => [name, () => `T=${s.temp}; n=08; m=1; ${command}`]))
    assertOwn(s, calls({
      quiet: 'mkdir $T/quiet >/dev/null 2>&1 </dev/null; true', errors: 'mkdir $T/errors >&2; true', quoted: `mkdir $T/quoted '*'; true`,
    }), calls({
      // Only 1 and 2 are surely open, zsh reads 12 as a word, and only the /dev/null of the root is always there.
      closed: 'mkdir $T/closed >&3; true', 'closed-error': 'mkdir $T/closed-error 2>&9; true', digits: 'ln -s /none $T/digits 12>&1', 'digits-file': 'ln -s /none $T/digits-file 12>/dev/null', zero: 'ls | mkdir $T/zero 0>&1; true', 'other-null': 'mkdir $T/other-null >$T/dev/null; true', 'near-null': 'mkdir $T/near-null >./dev/null; true',
      input: 'mkdir $T/input < /none/f; true', written: 'echo a < /none/f > $T/written; true', output: 'mkdir $T/output > /none/f; true', pattern: 'mkdir $T/pattern /none*; true', class: 'mkdir $T/class /[z]none; true', choice: 'mkdir $T/choice /none?; true', user: 'mkdir $T/user >~none; true', listed: 'cat /none* > $T/listed; true',
      // In zsh, a <1-5> is a pattern for a number, so it belongs to the name or keeps the command from running.
      range: 'echo a > "$T/range"<1-5>m; true', 'range-open': 'echo a > "$T/range-open"<->"m"; true', 'range-apart': 'echo a > "$T/range-apart" <1-5>"$T/m" | cat', 'range-stored': 'X=$(echo a > "$T/range-stored" <1-5>"$T/m"); true',
      // bash 3.2 has no &>>, and an error in a $( ) on the left side of a pipe hides in the status of the call.
      appended: 'true && a=$(echo a &>> ' + s.temp + '/appended) | true',
    }))
  } finally { s.cleanup() }
})

test('nothing is known behind a word that can end the call without a failure in zsh', () => {
  const s = sandbox()
  try {
    const calls = (kind, commands) => Object.fromEntries(Object.entries(commands).map(([name, command]) => [`${kind}-${name}`, () => `T=${s.temp}; ${command}; mkdir $T/${kind}-${name}; true`]))
    // zsh ends with the status 0 here, when it finds no user, no program, no file or no value for the word.
    const ending = {
      user: 'export X=~none', 'user-behind': 'export X=a:~none', program: 'export X==none', strict: 'set -u; export X=$x', 'strict-quoted': 'set -eu; export X="$x"', 'strict-default': 'set -u; export X=${x#a}', sum: 'export X=$((1 2))',
    }
    const known = {
      export: 'export Y=~/a Z="$T"', quoted: "export X='~none' Y=\"=none\"", strict: 'set -u; export X=$T', output: 'set -u; export X=$(echo $x)', stored: 'D=$(date); export X=$D',
    }
    assertOwn(s, calls('known', known), calls('ending', ending))
  } finally { s.cleanup() }
})

test('a command does not run when a shell reports an error for its assignment, its prefix or the block around it', () => {
  const s = sandbox()
  try {
    const calls = commands => Object.fromEntries(Object.entries(commands).map(([name, command]) => [name, () => `T=${s.temp}; ${command}; true`]))
    assertOwn(s, calls({
      assigned: `X=1 mkdir ${s.temp}/assigned`, prefixed: `env mkdir ${s.temp}/prefixed`, written: 'X=1 cat > $T/written', 'written-behind': 'nohup cat > $T/written-behind', 'before-block': 'mkdir $T/before-block; { true; } > /none/f',
    }), calls({
      // The first word behind a nohup or an env is a program, whatever it looks like.
      nohup: 'nohup A=1 mkdir $T/nohup', env: 'env exec mkdir $T/env', 'assigned-unknown': 'X=$x mkdir $T/assigned-unknown', timed: 'time E=== mkdir $T/timed', 'empty-output': 'mkdir $T/empty-output >/none/f; { }',
      'block-both': '{ mkdir $T/block-both; } &> /none/f', 'brackets-both': '(mkdir $T/brackets-both) &> /none/f', ended: 'A=1 exit 0; mkdir $T/ended',
      user: 'X=~none mkdir $T/user', strict: 'set -u; X=$x mkdir $T/strict', 'written-program': 'X==none cat > $T/written-program', sum: 'mkdir $T/sum <<< $((1 2))', 'text-strict': 'set -u; mkdir $T/text-strict <<< $x',
      'in-block': '{ mkdir $T/in-block; } > /none/f', 'in-brackets': '(mkdir $T/in-brackets) < /none/f', 'in-both': '{ { mkdir $T/in-both; }; } > /none/f', 'in-text': '{ mkdir $T/in-text; } <<< ~none', 'in-unread': '{ mkdir $T/in-unread; } \\\n> /none/f', 'in-open': '{ mkdir $T/in-open; echo a } > /none/f', 'in-rest': '{ mkdir $T/in-rest; cat <<$x\na\n$x\n} > /none/f',
    }))
  } finally { s.cleanup() }
})

test('an option is no path, and neither is the word that it takes', () => {
  const s = sandbox()
  try {
    assertOwn(s, {
      mode: n => `mkdir -m 700 ${s.temp}/${n}`, attached: n => `mkdir -m700 -p ${s.temp}/${n}`, empty: n => `E=; T=${s.temp}; mkdir $E $T/${n}`, known: n => `O=-p; mkdir $O ${s.temp}/${n}`,
      cloned: n => `cd ${s.temp}; git clone --depth 1 https://example.invalid/${n}.git`, named: n => `git clone -b main /elsewhere/x.git ${s.temp}/${n}`,
      fetched: n => `curl -s -o ${s.temp}/${n} https://host/`, 'fetched-long': n => `curl --output ${s.temp}/${n} https://host/`,
    }, {
      // curl knows no --output=file, and a - is its standard output.
      'fetched-equals': n => `curl --output=${s.temp}/${n} https://host/; true`, '-': () => `cd ${s.temp}; curl -o - https://host/; wget -O - https://host/`,
      combined: n => `cd ${s.temp}; mkdir -pm ${n} other`, reference: n => `touch -mr ${s.temp}/${n} x`, 'combined-target': n => `cp -rt /elsewhere ${s.temp}/x ${s.temp}/${n}`, unknown: n => `mkdir --other ${s.temp}/${n}`,
      variable: n => `O=-m; eval :; mkdir $O ${s.temp}/${n} x`, value: n => `O=-m; mkdir $O ${s.temp}/${n} x`, words: n => `O="700 -m"; mkdir $O ${s.temp}/${n} x`,
      'cloned-unknown': n => `eval :; git -C ${s.temp} clone --depth 1 /elsewhere/${n}.git`, 'cloned-more': n => `git clone /elsewhere/x.git ${s.temp}/${n} y; true`,
      'empty-value': n => `E=; mkdir -m $E ${s.temp}/${n} y; true`,
      // The mkdir of Linux reads an option behind an operand, and that of macOS makes a folder of its name.
      behind: n => `cd ${s.temp}; mkdir x -m ${n}`, 'behind-target': n => `cp /elsewhere/x ${s.temp}/${n} -S ${s.temp}`,
    })
  } finally { s.cleanup() }
})

test('a -- ends the options of a command, and a word behind it is a path also when it begins with a -', () => {
  const s = sandbox()
  try {
    assertOwn(s, {
      made: n => `mkdir -p -- ${s.temp}/${n}`, '-made': n => `cd ${s.temp}; mkdir -- ${n}`, cloned: n => `git clone -q -- /elsewhere/x.git ${s.temp}/${n}`,
    }, { behind: n => `cd ${s.temp}; mkdir x -- ${n}`, unknown: n => `mkdir --other -- ${s.temp}/${n}`, 'before-verb': n => `git -- clone /elsewhere/x.git ${s.temp}/${n}; true`, 'one-word': n => `T=${s.temp}; git "worktree add" -b k $T/${n}; true` })
  } finally { s.cleanup() }
})

test('a clone without a target has the name that git takes from its source', () => {
  const s = sandbox()
  try {
    const clone = source => () => `cd ${s.temp}; git clone ${source}`
    assertOwn(s, {
      slash: clone('https://host/team/slash.git/'), slashes: clone('/elsewhere/slashes//'), '.github': clone('https://host/team/.github.git'), '.dotted': clone('/elsewhere/.dotted/'), 'a.b': clone('/elsewhere/a.b'),
    }, { '.git': clone('/elsewhere/other/.git'), port: clone('https://port:80/') })
  } finally { s.cleanup() }
})

test('a value with a space counts between double quotes, and nowhere else', () => {
  const s = sandbox()
  try {
    const spaced = `${s.temp}/a b`
    assertOwn(s, {
      'a b': () => `T="${spaced}"; mkdir "$T"`, 'a bc': () => `T='${spaced}'; mkdir "\${T}c"`, 'a bd': () => `P="${s.temp}/a "; T="$P"bd; mkdir "$T"`,
    }, { b: () => `cd ${s.temp}; T="x b"; mkdir $T`, 'a be': () => `T="${spaced}"; mkdir $T"e"`, program: n => `V="A=1 B"; "$V" mkdir ${s.temp}/${n}; true`, 'quoted-program': n => `'A=1' mkdir ${s.temp}/${n}; true`, 'joined-program': n => `X=b; A$X=1 mkdir ${s.temp}/${n}; true` })
  } finally { s.cleanup() }
})

test('a command with an output to a file that can fail is no record', () => {
  const s = sandbox()
  try {
    assertOwn(s, { sure: n => `mkdir ${s.temp}/${n} > /dev/null 2>&1; true`, output: n => `true > ${s.temp}/${n}; true` }, {
      last: n => `mkdir ${s.temp}/${n} > /none/log 2>&1`, second: n => `cd ${s.temp}; echo > /none/log > ${n}; true`, hidden: n => `mkdir ${s.temp}/${n} > /none/log; true`, 'next-line': n => `mkdir ${s.temp}/${n} &> /none/log\ntrue`, input: n => `mkdir ${s.temp}/${n} < /none/list; true`,
      'before-pipe': n => `mkdir ${s.temp}/${n} > /none/log | cat`, pattern: n => `mkdir ${s.temp}/${n} /none* > /none/log; true`, between: n => `cp /elsewhere/x &> /none/log ${s.temp}/${n} & true`,
      // No file has such a name, so the command failed.
      folder: n => `echo > ${s.temp}/${n}/; true`, 'folder-quoted': n => `T=${s.temp}; echo > "$T/${n}"/; true`, touched: n => `touch ${s.temp}/${n}/; true`, fetched: n => `curl -o ${s.temp}/${n}/ https://host/; true`,
    })
  } finally { s.cleanup() }
})

test('an error in a word that ends only a part of the call leaves no record', () => {
  const s = sandbox()
  try {
    const failing = { unset: '$UNSET', user: '~nobody-here', program: '=nothing-here', all: '"$@"' }
    const document = (first, body, last = '') => n => `T=${s.temp}; set -u; ${first(n)}${last}\n${body}\nE\ntrue`
    const output = n => `cat <<E > "$T/${n}"`
    assertOwn(s, {
      stored: n => `T=${s.temp}; a=$(echo a > "$T/${n}"); true`, 'plain-document': document(output, 'a'), 'quoted-document': document(n => output(n).replace('<<E', "<<'E'"), '$UNSET `a`'),
      'output-first': document(n => `cat > "$T/${n}" <<E`, '$UNSET'), 'document-made': document(n => `mkdir $T/${n} <<-E`, 'a'),
      'export-stored': n => `V=$(date); export T=${s.temp} U=$V; mkdir $T/${n}`,
    }, {
      ...Object.fromEntries(Object.entries(failing).map(([name, word]) => [`stored-${name}`, n => `T=${s.temp}; set -u; a=$(echo ${word} > "$T/${n}"); true`])),
      'document-unset': document(output, '$UNSET'), 'document-output': document(output, '`false`'), 'document-made-unset': document(n => `mkdir $T/${n} <<E`, '$UNSET'), 'document-piped': document(output, '$UNSET', ' | true'),
      'export-piped': n => `set -u; V=1 | true; export T=${s.temp} U=$V; mkdir $T/${n}`, 'export-skipped': n => `set -u; false && V=1; true; export T=${s.temp} U=$V; mkdir $T/${n}`,
      'export-exported': n => `set -u; export V=1 | true; export T=${s.temp} U=$V; mkdir $T/${n}`, 'export-twice': n => `set -u; false && V=1; false && V=2; true; export T=${s.temp} U=$V; mkdir $T/${n}`,
    })
  } finally { s.cleanup() }
})

test('a program that writes to another place than its option says leaves no record', () => {
  const s = sandbox()
  try {
    assertOwn(s, {
      'one-output': n => `T=${s.temp}; curl -s -o $T/${n} https://example.invalid/a`, 'one-folder': n => `T=${s.temp}; unzip -q a.zip -d $T/${n}`,
    }, {
      'two-outputs': n => `T=${s.temp}; curl -s -o $T/${n} -o $T/b https://example.invalid/a`, 'own-name': n => `T=${s.temp}; curl -s -O -o $T/${n} https://example.invalid/a`,
      'part#1': n => `T=${s.temp}; curl -s -o "$T/${n}" "https://example.invalid/[1-2]"`, 'two-folders': n => `T=${s.temp}; unzip -q a.zip -d $T/${n} -d $T/b`,
      ...Object.fromEntries(['UNZIP', 'UNZIPOPT', 'ZIPINFO', 'CURL_HOME', 'GIT_DIR', 'WGETRC', 'XDG_CONFIG_HOME', 'LD_PRELOAD', 'DYLD_INSERT_LIBRARIES', 'COMMAND_MODE'].map(name => [`set-${name}`, n => `export ${name}=a; T=${s.temp}; unzip -q a.zip -d $T/${n}`])),
      '-': () => `cd ${s.temp}; touch -- -`,
    })
  } finally { s.cleanup() }
})

test('a folder that is gone is unknown, because it can have been a link', () => {
  const s = sandbox()
  try {
    const gone = `${s.temp}/gone`
    assertOwn(s, { there: n => `cd ${s.temp} && mkdir ${n}` }, {
      joined: n => `ln -s /none/deep ${gone} && cd ${gone} && mkdir ../${n} && mv ${gone} /none/moved`, apart: n => `cd ${gone}; mkdir ../${n}`, text: n => `cd ${gone}/.. && mkdir ${n}`,
    })
  } finally { s.cleanup() }
})

test('a folder or a link that the call can have made or replaced behind its use leaves no record', () => {
  const s = sandbox()
  try {
    const at = name => join(s.temp, name)
    for (const name of ['real', 'other', 'sub', 'closed', 'owned', 'inner', 'dotted', 'real/folder', 'real/late', 'real/turning', 'real/raised']) mkdirSync(at(name))
    symlinkSync(at('real'), at('old-link'))
    symlinkSync(at('real/folder'), at('deep-link'))
    symlinkSync('target', at('early-link'))
    symlinkSync('new-link', at('chain'))
    const calls = {
      'sub/kept': `cd ${at('sub')}; mkdir kept`, 'old-link/linked': `T=${s.temp}; cd $T/old-link; mkdir linked`, 'new-folder/joined': `T=${s.temp}; mkdir $T/new-folder && cd $T/new-folder && mkdir joined`,
      // A cd that failed leaves the call in its old folder, also when the folder is there today.
      'new-folder/late': `T=${s.temp}; cd $T/new-folder; mkdir late; mkdir $T/new-folder`, 'closed/opened': `T=${s.temp}; cd $T/closed; mkdir opened; chmod 755 $T/closed`,
      'sub/moved': `T=${s.temp}; cd $T/sub && mv $T/sub $T/away && mv $T/other $T/sub && mkdir moved`,
      'new-link/turned': `T=${s.temp}; cd $T/new-link && ln -sfn $T/other $T/new-link && mkdir turned`, 'new-link/through': `T=${s.temp}; mkdir $T/new-link/through; ln -sfn $T/other $T/new-link`,
      'owned/taken': `T=${s.temp}; cd $T/owned; mkdir taken; chown me $T/owned`, 'new-folder/background': `T=${s.temp}; cd $T/new-folder && mkdir background & true`,
      // A program put an old folder into a new one.
      'new-folder/inner/carried': `T=${s.temp}; cd $T/new-folder/inner; mkdir carried; ./carry inner new-folder`,
      // Behind a link a .. of a cd is another folder for the shell than for the operating system.
      'late/logical': `T=${s.temp}; cd $T/deep-link/../late; mkdir logical; mkdir $T/late`, 'turning/across': `T=${s.temp}; cd $T/deep-link/../turning && ln -sfn $T/other $T/turning && mkdir across`,
      'late/fallen': `T=${s.temp}; cd $T/deep-link/../late && mkdir fallen && mkdir $T/late`, 'sub/above': `T=${s.temp}; cd $T/new-folder/../sub; mkdir above; mkdir $T/new-folder`,
      'raised/across': `T=${s.temp}; cd $T/up-link/../raised && mkdir across && mkdir $T/raised && ln -sfn $T/other $T/up-link`, 'dotted/kept': `T=${s.temp}; cd $T/sub/../dotted && mkdir kept`,
      // A new folder can stand where an old link was.
      'replaced/direct': `T=${s.temp}; mkdir $T/replaced/direct; rm $T/replaced; mkdir $T/replaced`, 'replaced/inside': `T=${s.temp}; cd $T/replaced && mkdir inside && rm $T/replaced && mkdir $T/replaced`,
      // An old link can name a folder or a link that is new.
      'target/joined': `T=${s.temp}; mkdir $T/target && cd $T/early-link && mkdir joined`, 'target/early': `T=${s.temp}; cd $T/early-link; mkdir early; mkdir $T/target`,
      'new-link/chained': `T=${s.temp}; cd $T/chain && ln -sfn $T/other $T/new-link && mkdir chained`, 'new-link/behind': `T=${s.temp}; mkdir $T/chain/behind; ln -sfn $T/other $T/new-link`,
    }
    // The calls made the link and the folder too, or put them in the place of others.
    const make = () => {
      for (const name of ['new-link', 'turning', 'up-link']) symlinkSync(at('other'), at(name))
      for (const name of ['new-folder', 'late', 'target', 'raised', 'replaced']) mkdirSync(at(name))
      renameSync(at('inner'), at('new-folder/inner'))
      for (const path of Object.keys(calls)) mkdirSync(at(path))
    }
    const own = ownEntries(s, make, Object.values(calls).map(command => [command]), ['sub', 'old-link', 'new-folder', 'closed', 'new-link', 'owned', 'new-folder/inner', 'late', 'turning', 'target', 'raised', 'replaced', 'dotted'].map(at))
    assert.deepEqual(own, ['sub/kept', 'old-link/linked', 'dotted/kept'].map(at))
  } finally { s.cleanup() }
})

test('a path through a folder that cannot be read or is gone is no record, and stops no listing', () => {
  const s = sandbox()
  try {
    writeFileSync(join(s.temp, 'file'), '')
    for (const [name, target] of Object.entries({ circle: 'circle', here: '.' })) symlinkSync(target, join(s.temp, name))
    const others = Object.fromEntries(['file', 'x'.repeat(300), 'gone'].map((folder, index) => [`through${index}`, name => `mkdir -p ${s.temp}/${folder}/../${name}`]))
    // The time shows that a circle ends at once, and that no link is read again for each link behind it.
    assertOwn(s, { direct: name => `mkdir -p ${s.temp}/${name}`, linked: name => `mkdir -p ${s.temp}/${'here/'.repeat(24)}${name}` }, { ...others, circled: name => `T=${s.temp}; mkdir -p${` $T/circle/../${name}`.repeat(1000)}` })
  } finally { s.cleanup() }
})

test('a source without a name, an empty target and a name that a program reads in another way leave no record', () => {
  const s = sandbox()
  try {
    assertOwn(s, {
      copied: n => `T=${s.temp}; cp /elsewhere/${n} $T`, dated: n => `T=${s.temp}; touch $T/a $T/${n}`,
    }, {
      '20261225': n => `cd ${s.temp}; touch ${n} b`, '1225120026': n => `cd ${s.temp}; touch ${n} b`, contents: n => `T=${s.temp}; cp -R /elsewhere/${n}/ $T; true`,
      'own.bundle': n => `cd ${s.temp}; git clone /elsewhere/${n}`, own: n => `cd ${s.temp}; git clone /elsewhere/${n}.git`, number1: n => `T=${s.temp}; n=1; true {n}> /dev/null; mkdir $T/${n.slice(0, -1)}$n; true`,
      third: n => `git clone /elsewhere/a ${s.temp}/${n} b; true`, 'no-folder': n => `cp -t "" /elsewhere/a ${s.temp}/${n}; true`,
    })
    // The coreutils refuse a second template, and then the printed path comes from the listing.
    const paths = ['one.Ab12Cd', 'two.Ab12Cd'].map(name => join(s.temp, name))
    assert.deepEqual(marked(s, paths.map(path => basename(path)), [[`T=${s.temp}; mktemp -d $T/one.XXXXXX`, paths[0]], [`T=${s.temp}; mktemp -d -q $T/two.XXXXXX $T/b.XXXXXX; ls -d $T/two.*`, paths[1]]]), ['one.Ab12Cd'])
    // Through the link that the command made, the names .. and . lead to another folder.
    const at = name => join(s.temp, name)
    mkdirSync(at('others/folder'), { recursive: true })
    const make = () => {
      symlinkSync('..', at('others/folder/up'))
      symlinkSync('.', at('others/folder/here'))
    }
    const own = ownEntries(s, make, [`ln -s .. ${at('others/folder/up')}`, `ln -s . ${at('others/folder/here')}`].map(command => [command]), [s.temp, at('others'), at('others/folder')])
    assert.deepEqual(own, ['others/folder/here', 'others/folder/up'].map(at))
  } finally { s.cleanup() }
})

test('zsh runs the command behind an empty one only when the left side of the && did not fail', () => {
  const s = sandbox()
  try {
    const call = text => n => `T=${s.temp}; ${text}mkdir $T/${n}; true`
    assertOwn(s, { lines: n => `T=${s.temp}; true &&\n\nmkdir $T/${n}`, noted: n => `T=${s.temp}; true && # c\nmkdir $T/${n}` }, {
      empty: call('false && ; '), 'empty-line': call('false && ;\n'), 'line-empty': call('false &&\n; '), 'note-empty': call('false && # c\n; '), twice: call('false && ; ; '), tight: call('false &&; '),
      'perhaps-set': n => `T=${s.temp}; set -u; [ -d /none ] && Y=1; date; export X=$Y; mkdir $T/${n}; true`, 'piped-set': n => `T=${s.temp}; set -u; Y=1 | cat; export X=$Y; mkdir $T/${n}`,
    })
  } finally { s.cleanup() }
})

test('a branch is no record when the command names two, or can stand in another repository', () => {
  const s = sandbox()
  try {
    const names = { one: name => `git -C ${s.repo} switch -c ${name}`, first: name => `git -C ${s.repo} switch -c ${name} -c other`, second: name => `git -C ${s.repo} checkout -b other -b ${name}`, third: name => `git -C ${s.repo} worktree add -b ${name} -b other ${s.temp}/tree`, reason: name => `git -C ${s.repo} worktree add --lock --reason ${name} ../tree`, moved: name => `git -C ${s.repo} -C ../other branch ${name}`, turned: name => `cd ${s.temp}/link/repo && ln -sfn ${s.root} ${s.temp}/link && git branch ${name}`, linked: name => `git -C ${s.temp}/link/repo branch ${name}; ln -sfn ${s.root} ${s.temp}/link`, nested: name => `git -C ${s.repo}/nested branch ${name}`, bare: name => `git -C ${s.repo}/bare.git branch ${name}`, outside: name => `git -C ${s.repo}/out branch ${name}`, nowhere: name => `git -C ${s.temp} branch ${name}`, inside: name => `git -C ${s.repo}/sub branch ${name}`, tree: name => `git -C ${s.wt('clean')} branch ${name}` }
    for (const folder of ['sub', 'nested']) mkdirSync(join(s.repo, folder))
    mkdirSync(join(s.root, 'other/inner'), { recursive: true })
    for (const folder of [join(s.repo, 'nested'), join(s.root, 'other')]) git(folder, 'init', '-q')
    git(s.repo, 'init', '-q', '--bare', 'bare.git')
    symlinkSync(join(s.root, 'other/inner'), join(s.repo, 'out'))
    beginCalls()
    symlinkSync(s.root, join(s.temp, 'link'))
    for (const name of [...Object.keys(names), 'gone', 'turned-folder']) git(s.repo, 'branch', name)
    const transcript = join(s.root, 't.jsonl')
    // The working folder of a call has to be the same folder today too.
    const placed = Object.entries({ gone: join(s.repo, 'gone'), 'turned-folder': join(s.temp, 'link/repo') }).flatMap(([name, cwd]) => toolLines(name, 'Bash', { command: `git branch ${name}` }).map(row => JSON.stringify({ ...JSON.parse(row), cwd })))
    writeFileSync(transcript, [...Object.entries(names).flatMap(([name, command]) => toolLines(name, 'Bash', { command: command(name) })), ...placed].join('\n') + '\n')
    const out = s.runInventory('--repo', s.repo, '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.deepEqual(JSON.parse(out.stdout).repos[0].branches.filter(branch => branch.own).map(branch => branch.name), ['inside', 'one', 'tree'])
    const asked = readFileSync(s.calls, 'utf8').split('\n').filter(line => line.includes('--git-common-dir'))
    assert.ok(asked.some(line => line.includes(`-C ${s.repo} `)))
    assert.deepEqual(asked, [...new Set(asked)], 'git is asked twice for one folder')
  } finally { s.cleanup() }
})

test('a branch is no record when git fails, and the variables of a git hook change nothing', () => {
  const s = sandbox()
  try {
    const other = join(s.root, 'other')
    mkdirSync(other)
    git(other, 'init', '-q')
    beginCalls()
    const folders = { here: s.repo, elsewhere: other, nowhere: s.temp }
    const transcript = join(s.root, 't.jsonl')
    for (const name of Object.keys(folders)) git(s.repo, 'branch', name)
    writeFileSync(transcript, Object.entries(folders).flatMap(([name, folder]) => toolLines(name, 'Bash', { command: `git -C ${folder} branch ${name}` })).join('\n') + '\n')
    const list = () => {
      const out = s.runInventory('--repo', s.repo, '--transcript', transcript, '--json')
      assert.equal(out.status, 0, out.stderr)
      return JSON.parse(out.stdout).repos[0]
    }
    const ownNames = ({ branches }) => branches.filter(branch => branch.own).map(branch => branch.name)
    const expected = list()
    assert.deepEqual(ownNames(expected), ['here'])
    assert.equal(expected.worktrees.find(worktree => worktree.path === s.wt('dirty')).changes, 2)
    const index = join(s.root, 'index') // an empty index knows no file, so a.txt counts as deleted and as new
    writeFileSync(index, '')
    for (const [name, value] of Object.entries({ GIT_DIR: join(s.repo, '.git'), GIT_COMMON_DIR: join(s.repo, '.git'), GIT_WORK_TREE: s.repo, GIT_INDEX_FILE: index })) {
      s.env[name] = value
      assert.deepEqual(list(), expected, name)
      delete s.env[name]
    }
    const wrapper = join(s.root, 'bin/git')
    writeFileSync(wrapper, readFileSync(wrapper, 'utf8').replace('\nexec', '\ncase "$*" in *--git-common-dir*) exit 128 ;; esac\nexec'))
    assert.deepEqual(ownNames(list()), [])
  } finally { s.cleanup() }
})

test('a branch is no record behind a cd whose folder is missing as its text names it', () => {
  const s = sandbox()
  try {
    // The repository has no folder sub, so bash goes to the one beside the folder that the link names. No cd goes to a file.
    for (const name of ['deep', 'sub']) mkdirSync(join(s.temp, name))
    symlinkSync(join(s.temp, 'deep'), join(s.repo, 'up'))
    mkdirSync(join(s.repo, 'inner'))
    beginCalls()
    const calls = { inside: `cd ${s.repo}/inner && git branch inside`, beside: `cd ${s.repo}/up/../sub && git branch beside`, file: `cd ${s.repo}/a.txt; git branch file; true` }
    for (const name of Object.keys(calls)) git(s.repo, 'branch', name)
    const transcript = join(s.root, 't.jsonl')
    writeFileSync(transcript, Object.entries(calls).flatMap(([name, command]) => toolLines(name, 'Bash', { command })).join('\n') + '\n')
    const out = s.runInventory('--repo', s.repo, '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.deepEqual(JSON.parse(out.stdout).repos[0].branches.filter(branch => branch.own).map(branch => branch.name), ['inside'])
  } finally { s.cleanup() }
})

test('no shell reads the path of a Write call, so each of its signs is text', () => {
  const s = sandbox()
  try {
    const names = ['{id}.json', 'a<b>', 'a$b', 'a\\b', '=c']
    const transcript = join(s.root, 't.jsonl')
    writeFileSync(transcript, names.flatMap((name, index) => toolLines(`t${index}`, 'Write', { file_path: `${s.temp}/${name}`, content: 'x' }, '')).join('\n') + '\n')
    for (const name of names) writeFileSync(join(s.temp, name), 'x')
    const out = s.runInventory('--dir', s.temp, '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.deepEqual(JSON.parse(out.stdout).dirs[0].entries.filter(entry => entry.own).map(entry => basename(entry.path)).sort(), names.toSorted())
  } finally { s.cleanup() }
})

// The names that a shell prints for a list of its builtins and reserved words, or none when it is not on this computer.
const shellNames = (shell, command) => (existsSync(shell) ? spawnSync(shell, ['-c', command], { encoding: 'utf8' }).stdout.split('\n').filter(Boolean) : [])

test('a builtin or a reserved word is known only when it cannot change the shell', () => {
  const s = sandbox()
  try {
    const printed = [...shellNames('/bin/bash', 'compgen -b; compgen -k'), ...shellNames('/bin/zsh', 'zmodload zsh/parameter; print -l ${(k)builtins} ${(k)reswords}')]
    // They stand in the manuals of bash 5.3 and zsh 5.9, and not in each of these shells.
    const written = ['compopt', 'coproc', 'mapfile', 'readarray', 'private', 'sysread', 'sysopen', 'zstat', 'strftime', 'zselect', 'ztie', 'zf_ln', 'pcre_match', 'ztcp', 'clone', 'example']
    const harmless = [':', '[', 'echo', 'false', 'pwd', 'true']
    // No shell runs a call with one of these alone.
    const syntax = ['then', 'else', 'elif', 'do', '{']
    const names = [...new Set([...printed, ...written])].filter(name => !harmless.includes(name) && !syntax.includes(name))
    const others = Object.fromEntries(names.map((name, index) => [`other${index}x1`, () => `n=1; ${name} a; mkdir ${s.temp}/other${index}x$n`]))
    // These need words of another kind than a, or have a rule of their own.
    const allowed = names.filter(name => /^(?:chgrp|chmod|chown|ln|mkdir|mv|rm|rmdir|stat|sync|export|cd|test|type|whence|where|which)$/.test(name))
    const own = Object.fromEntries(harmless.map((name, index) => [`harmless${index}x1`, () => `n=1; ${name} a; mkdir ${s.temp}/harmless${index}x$n`]))
    for (const name of allowed) { const key = `other${names.indexOf(name)}x1`; own[key] = others[key]; delete others[key] }
    assertOwn(s, own, others)
  } finally { s.cleanup() }
})

test('a builtin that runs or changes something is unknown with every word behind it', () => {
  const s = sandbox()
  try {
    const known = { pipefail: 'set -o pipefail', set: 'set -euo pipefail', format: "printf '%s\\n' a", waited: 'wait 1', type: 'type cat' }
    const changes = {
      read: 'jobs -x read n <<< 5', format: 'jobs -x printf -v n 5', unset: 'jobs -x unset n', declare: "jobs -x declare n''=5", eval: "jobs -x eval 'n''=5'",
      positional: 'set -- n=5', noglob: 'set -f', option: 'setopt shwordsplit', shopt: 'shopt -s nullglob', trap: "trap 'n=5' DEBUG", getopts: 'getopts a n -a', mapfile: 'mapfile n', history: 'fc -s', hash: 'hash -p /x mkdir', source: '. ./x', number: "printf '%d' n++", stored: 'read n',
    }
    const calls = (kind, commands) => Object.fromEntries(Object.entries(commands).map(([name, command]) => [`${kind}-${name}1`, () => `n=1; ${command}; mkdir ${s.temp}/${kind}-${name}$n`]))
    assertOwn(s, calls('known', known), calls('changed', changes))
  } finally { s.cleanup() }
})

test('a .. behind a link is the folder that the command makes, and for a cd the one in its text', () => {
  const s = sandbox()
  try {
    // link stands in the listed folder and leads out of it, and back stands outside and leads into it.
    mkdirSync(join(s.root, 'outside/inner'), { recursive: true })
    symlinkSync(join(s.root, 'outside/inner'), join(s.temp, 'link'))
    symlinkSync(join(s.temp, 'busy-task.Ef34Gh'), join(s.root, 'back'))
    assertOwn(s, {
      into: n => `cd ${s.root}/back; mkdir ../${n}`, 'into-path': n => `mkdir ${s.root}/back/../${n}`, 'into-copy': n => `cp /elsewhere/${n} /elsewhere/x ${s.root}/back/..`, 'into-target': n => `cp -t ${s.root}/back/.. /elsewhere/${n}`, text: n => `cd ${s.temp}/link; cd ..; mkdir ${n}`,
    }, {
      out: n => `cd ${s.temp}/link; mkdir ../${n}`, 'out-path': n => `mkdir ${s.temp}/link/../${n}`, 'out-copy': n => `cp /elsewhere/${n} /elsewhere/x ${s.temp}/link/..`, 'out-target': n => `cp -t ${s.temp}/link/.. /elsewhere/${n}`, 'text-back': n => `cd ${s.root}/back; cd ..; mkdir ${n}`,
      // The first folder of the path is not there, or only mkdir finds the last one: then bash goes elsewhere than the text says.
      missing: n => `cd ${s.root}; cd none/../temp; mkdir ${n}`, 'missing-last': n => `cd ${s.temp}/link/../inner; mkdir ../${n}`,
    })
  } finally { s.cleanup() }
})

test('a call begins in the folder of its row, which is unknown beside a cd that the script does not follow', () => {
  const s = sandbox()
  try {
    const calls = { start: 'mkdir start', left: 'cd /; mkdir left', word: 'echo cd /; mkdir word', behind: 'mkdir behind; eval "$x"' }
    for (const name of Object.keys(calls)) mkdirSync(join(s.temp, name))
    const rows = Object.entries(calls).flatMap(([name, command]) => toolLines(name, 'Bash', { command })).map(row => JSON.stringify({ ...JSON.parse(row), cwd: s.temp }))
    writeFileSync(join(s.root, 't.jsonl'), rows.join('\n') + '\n')
    const out = s.runInventory('--dir', s.temp, '--transcript', join(s.root, 't.jsonl'), '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.deepEqual(JSON.parse(out.stdout).dirs[0].entries.filter(e => e.own).map(e => basename(e.path)).sort(), ['behind', 'start'])
  } finally { s.cleanup() }
})

test('a word that begins with = is no path, because zsh puts the path of a program in its place', () => {
  const s = sandbox()
  try {
    assertOwn(s, { '=own': n => `cd ${s.temp}; touch ./${n}` }, { '=ls': n => `cd ${s.temp}; touch ${n}` })
  } finally { s.cleanup() }
})

test('a very long call is read, but nothing in it that needs the certain text', () => {
  const s = sandbox()
  try {
    const long = length => `cat <<E\n${'a\n'.repeat(length / 2)}E\n`
    assertOwn(s, { written: n => `${long(16_000_000)}mkdir ${s.temp}/${n}`, short1: () => `n=1; ${long(1_000)}mkdir ${s.temp}/short$n` }, { long1: () => `n=1; ${long(16_000_000)}mkdir ${s.temp}/long$n` })
  } finally { s.cleanup() }
})

// A hole at the end of a file: it reads as NUL bytes without a newline, and takes no place on the disk.
const addHole = (file, bytes) => truncateSync(file, statSync(file).size + bytes)
const ownNames = out => JSON.parse(out.stdout).dirs[0].entries.filter(e => e.own).map(e => basename(e.path))

test('a transcript longer than the longest text is read to its last line', () => {
  const s = sandbox()
  try {
    const transcript = join(s.root, 'long.jsonl')
    writeFileSync(transcript, '')
    const LINES = 9
    for (let line = 0; line < LINES; line++) {
      addHole(transcript, Math.ceil(constants.MAX_STRING_LENGTH / (LINES - 1)))
      appendFileSync(transcript, '\n')
    }
    mkdirSync(join(s.temp, 'behind'))
    // The last line has no newline.
    appendFileSync(transcript, toolLines('t1', 'Bash', { command: `mkdir ${s.temp}/behind` }).join('\n'))
    const out = s.runInventory('--dir', s.temp, '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.equal(out.stderr, '')
    assert.deepEqual(ownNames(out), ['behind'])
  } finally { s.cleanup() }
})

test('a line longer than the longest text is named, and the lines around it are read', () => {
  const s = sandbox()
  try {
    const transcript = join(s.root, 'line.jsonl')
    for (const name of ['before', 'inside', 'behind']) mkdirSync(join(s.temp, name))
    const [script, scriptEnd] = toolLines('t2', 'REPL', { code: 'run()' })
    writeFileSync(transcript, [...toolLines('t1', 'Bash', { command: `mkdir ${s.temp}/before` }), script, scriptEnd, ''].join('\n'))
    addHole(transcript, constants.MAX_STRING_LENGTH + 1)
    // The start of the script that ran this command can stand in the line that was not read. Its row is a second
    // younger than the folder, because a folder made in the millisecond of the row counts as made by the call.
    const virtual = toolLines('t3', 'Bash', { command: `mkdir ${s.temp}/inside` }, '', new Date(Date.now() + 1000).toISOString()).map(line => JSON.stringify({ ...JSON.parse(line), isVirtual: true }))
    appendFileSync(transcript, ['', ...virtual, ...toolLines('t4', 'Bash', { command: `mkdir ${s.temp}/behind` }), ''].join('\n'))
    const out = s.runInventory('--dir', s.temp, '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.equal(out.stderr, `${transcript}:5 is longer than ${constants.MAX_STRING_LENGTH} bytes and was not read: what its calls created has own=no\n`)
    assert.deepEqual(ownNames(out).sort(), ['before', 'behind'])
  } finally { s.cleanup() }
})

test('a line ends only at a newline, and a character on the edge of two chunks stays whole', () => {
  const s = sandbox()
  try {
    const transcript = join(s.root, 'signs.jsonl')
    const names = ['a\u2028b', 'ű€😀']
    for (const name of names) mkdirSync(join(s.temp, name))
    // Longer than a chunk of the script, so that each of the four shifts puts another byte of a character on an edge.
    const wide = '😀'.repeat(600_000)
    writeFileSync(transcript, [0, 1, 2, 3].flatMap(shift => [
      ...toolLines(`w${shift}`, 'Bash', { command: `: ${'x'.repeat(shift)}${wide}` }),
      ...toolLines(`m${shift}`, 'Bash', { command: `mktemp -d ${s.temp}/${shift}.XXXXXX` }, `${wide}\n${s.temp}/${shift}.Zz11Yy\n`),
    ]).concat(names.flatMap((name, index) => toolLines(`t${index}`, 'Bash', { command: `mkdir '${s.temp}/${name}'` }))).join('\n'))
    for (const shift of [0, 1, 2, 3]) mkdirSync(join(s.temp, `${shift}.Zz11Yy`))
    const out = s.runInventory('--dir', s.temp, '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.ok(readFileSync(transcript, 'utf8').includes('\u2028'), 'JSON.stringify writes the sign as it is')
    assert.deepEqual(ownNames(out).sort(), [...names, '0.Zz11Yy', '1.Zz11Yy', '2.Zz11Yy', '3.Zz11Yy'].sort())
  } finally { s.cleanup() }
})

test('the outputs that no record needs are not kept in memory', () => {
  const s = sandbox()
  try {
    const transcript = join(s.root, 'outputs.jsonl')
    mkdirSync(join(s.temp, 'behind'))
    const output = 'x'.repeat(4_000_000)
    const OUTPUTS = 100
    const HEAP_MEGABYTES = 200 // half of what the outputs take together
    writeFileSync(transcript, '')
    for (let index = 0; index < OUTPUTS; index++) appendFileSync(transcript, toolLines(`o${index}`, 'Bash', { command: 'ls' }, output).join('\n') + '\n')
    appendFileSync(transcript, toolLines('t1', 'Bash', { command: `mkdir ${s.temp}/behind` }).join('\n') + '\n')
    const out = spawnSync(process.execPath, [`--max-old-space-size=${HEAP_MEGABYTES}`, script, '--dir', s.temp, '--transcript', transcript, '--json'], { encoding: 'utf8', env: s.env, timeout: LONGEST_RUN_MS })
    assert.equal(out.status, 0, out.stderr)
    assert.deepEqual(ownNames(out), ['behind'])
  } finally { s.cleanup() }
})

test('a long calculation that does not end as one is read in no time', () => {
  const s = sandbox()
  try {
    const sum = Array.from({ length: 40 }, (_, index) => `$t${2000 + index}`).join(' + ')
    assertOwn(s, { before: n => `mkdir ${s.temp}/${n}; echo $(( ${sum} ) / 12 ))` })
  } finally { s.cleanup() }
})

test('an entry whose call has a form that the script does not know stays in the list, with own=no', () => {
  const s = sandbox()
  try {
    const calls = { uncertain: `T=${s.temp}; eval "$x"; mkdir $T/uncertain`, certain: `T=${s.temp}; mkdir $T/certain` }
    assert.deepEqual(marked(s, Object.keys(calls), Object.values(calls).map(command => [command])), ['certain'])
    const out = s.runInventory('--dir', s.temp, '--transcript', join(s.root, 't.jsonl'))
    assert.equal(out.status, 0, out.stderr)
    const line = name => out.stdout.split('\n').find(text => text.includes(join(s.temp, name)))
    assert.match(line('uncertain'), /own=no/)
    assert.match(line('certain'), /own=yes/)
  } finally { s.cleanup() }
})

test('a variable is unknown when its assignment stands in an open block, a pipe, a quote or a here-document', () => {
  const s = sandbox()
  try {
    const set = `\nT=${s.temp}\n`
    const blocks = {
      if: `if [ -z "$T" ]; then${set}fi`, case: `case x in\n(y) echo y ;;\nz)${set};; esac`, for: `for i in 1; do${set}done`,
      while: `while false; do${set}done`, until: `until true; do${set}done`, select: `select i in 1; do${set}done`,
      function: `f() {${set}}`, group: `{${set}}`, subshell: `(${set})`, substitution: `D=$(${set})`,
      word: `for i in 1; do echo done\ndone.sh${set}done`, comment: `# don't\nif false; then # can't${set}fi`,
      escaped: `echo "\\""\nif false; then # "${set}fi`,
      quote: `echo "${set}"`, single: `echo '${set}'`, backtick: `D=\`${set}\``, document: `cat <<EOF${set}EOF`,
      pipe: `true | T=${s.temp}`, piped: `T=${s.temp} | true`, line: `true |\nT=${s.temp}`, background: `T=${s.temp} & true`, list: `T=${s.temp} && true & true`,
    }
    const names = Object.keys(blocks)
    assert.deepEqual(marked(s, names, names.map(name => [`${blocks[name]}\nmkdir "$T/${name}"`])), [])
  } finally { s.cleanup() }
})

test('the folder is unknown after a cd in a block, in a pipe or in a part that may not have run', () => {
  const s = sandbox()
  try {
    const cds = {
      subshell: `(cd ${s.temp}; true)`, alone: `(cd ${s.temp})`, group: `{ cd ${s.temp}; }`, pipe: `cd ${s.temp} | true`,
      condition: `if false; then\ncd ${s.temp}\nfi`, chain: `false && cd ${s.temp}`, body: `f() {\ncd ${s.temp}\n}`,
      then: `if false; then cd ${s.temp}; fi`, background: `cd ${s.temp} & true`, inner: `D=$(true; cd ${s.temp}; pwd)`,
    }
    const names = Object.keys(cds)
    // The folder before the cd is no answer either: the cd may have run.
    const back = ['if', 'and', 'or'].map(name => `back-${name}`)
    assert.deepEqual(marked(s, [...names, ...back, 'back-then', 'back-not', 'back-pushd', 'popped', 'sibling', 'bracket', 'within', 'again'], [
      ...names.map(name => [`cd /; ${cds[name]}; mkdir ${name}`]),
      [`cd ${s.temp}; if true; then cd /; fi; mkdir back-then`],
      [`cd ${s.temp}; ! cd /; mkdir back-not`],
      [`cd ${s.temp}; pushd /; mkdir back-pushd`],
      [`cd /; pushd ${s.temp}; popd; mkdir popped`],
      [`cd /; (cd ${s.temp}; true); (mkdir sibling)`],
      // The cd right behind $( is not read, so the folder inside is unknown.
      [`cd ${s.temp}; D=$(cd /; mkdir bracket ; pwd)`],
      [`cd ${s.temp}; if true; then\ncd /\nfi; mkdir back-if`],
      [`cd ${s.temp}; true && cd /; mkdir back-and`],
      [`cd ${s.temp}; false || cd /; mkdir back-or`],
      // Nothing is known in a block or behind one, also when only one folder is possible.
      [`(cd ${s.temp} && mkdir within && true)`],
      [`(cd /; true); cd ${s.temp}; mkdir again`],
    ]), [])
  } finally { s.cleanup() }
})

test('a command inside a condition, a loop or a function body is no record, since it may not have run', () => {
  const s = sandbox()
  try {
    const make = name => `\nmkdir ${s.temp}/${name}\n`
    const blocks = {
      if: `if false; then${make('if')}fi`, case: `case x in\ny)${make('case')};; esac`, for: `for i in $(true); do${make('for')}done`,
      while: `while false; do${make('while')}done`, until: `until true; do${make('until')}done`,
      function: `f() {${make('function')}}`, keyword: `function f {${make('keyword')}}`, subshell: `f() (${make('subshell')})`,
      inner: `if false; then\n{${make('inner')}}\nfi`, both: `function f() {${make('both')}}`, apart: `f()\n# note\n{${make('apart')}}`,
      count: `echo $#; if false; then${make('count')}fi`, hash: `echo a#b; if false; then${make('hash')}fi`, bracket: `f() (\necho \${x%)}${make('bracket')})`,
    }
    const surely = { group: `{${make('group')}}`, parentheses: `(${make('parentheses')})`, after: `f() { true; }${make('after')}` }
    const all = { ...blocks, ...surely }
    assert.deepEqual(marked(s, Object.keys(all), Object.values(all).map(command => [command])), Object.keys(surely).sort())
  } finally { s.cleanup() }
})

test('a command that the call skipped, or that is only text in it, is no record', () => {
  const s = sandbox()
  try {
    const make = name => `mkdir ${s.temp}/${name}`
    const skipped = {
      line: n => `false &&\n${make(n)}\ntrue`, note: n => `false && # note\n\n${make(n)}\ntrue`, group: n => `false && { true; ${make(n)}; }; true`,
      parentheses: n => `false && (\n${make(n)}\n)\ntrue`, quoted: n => `false && echo "$(true; ${make(n)} ; true)"; true`, alternative: n => `true || { true; ${make(n)}; }`,
      // The call succeeds although the left side of the && failed.
      pipe: n => `(false && ${make(n)}) | cat`, pipes: n => `(false && ${make(n)}) | (cat)`, substitution: n => `echo "$(false && ${make(n)} )"`,
      nested: n => `echo $( (false && ${make(n)}) )`, backtick: n => `echo \`false && ${make(n)} \``, not: n => `! (false && ${make(n)})`, failed: n => `! ${make(n)}`,
      background: n => `false && ${make(n)} & true`, last: n => `false && ${make(n)} &`, reader: n => `false && true | ${make(n)}; true`,
      exit: n => `test -d x && exit 0; ${make(n)}`, status: n => `if true; then exit; fi; ${make(n)}`,
      // An exit that ends only a process of its own does not fail the call.
      'exit-parentheses': n => `(exit 1; ${make(n)}); true`, 'exit-behind': n => `D=$(exit 1; ${make(n)} ); true`, 'exit-substitution': n => `D=$(true; exit 1; ${make(n)} ); true`,
      'exit-quoted': n => `echo "$(exit 1; ${make(n)} )"`, 'exit-backtick': n => `D=\`exit 1; ${make(n)} \`; true`, 'exit-brace': n => `D=$({ exit 1; ${make(n)}; }); true`,
      'exit-group': n => `{ exit 1; ${make(n)}; } | cat`, 'exit-none': n => `exit 256; ${make(n)}`,
      return: n => `test -d x && return; ${make(n)}`, 'return-group': n => `{ return 1; ${make(n)}; } | cat`,
      exec: n => `exec true; ${make(n)}`, 'exec-redirected': n => `exec 2>&1 > "log" true; ${make(n)}`, 'exec-behind': n => `D=$(exec true; ${make(n)} ); true`,
      'exit-piped': n => `if true; then exit 1; fi | cat; ${make(n)}`, 'exit-last': n => `true | exit 1; ${make(n)}`, 'exit-list': n => `if true; then exit 1; fi & ${make(n)}`,
      'exit-loop': n => `echo x | while read x; do exit 1; done; ${make(n)}`,
      // These ran: what follows an exit in a pipe or an & is not looked at.
      'exit-pipe': n => `exit 1 | cat; ${make(n)}`, 'exit-background': n => `exit 1 & ${make(n)}`,
      // The << of arithmetic hides the lines behind it, and the last of them says that the call succeeded anyway.
      shift: n => `false && ${make(n)} $((1<<2))\ntrue`, 'shift-chain': n => `false && ${make(n)} $((1<<2)) &&\ntrue\ntrue`,
      // These ran, but nothing is known in a block or behind one, and behind an &.
      'before-end': n => `(cd ${s.temp} && mkdir ${n}) && true`, 'before-file': n => `(cd ${s.temp} && mkdir ${n}) > /dev/null`,
      'before-list': n => `T=${s.temp}; true & mkdir $T/${n}`, 'before-group': n => `T=${s.temp} && (true & true); mkdir $T/${n}`,
      // Text, not commands.
      comment: n => `# note; ${make(n)}`, close: n => `true;# note; ${make(n)}`, space: n => `cat << EOF\n${make(n)}\nEOF`, document: n => `cat <<EOF\n${make(n)}\nEOF`, single: n => `cat <<'E F'\n${make(n)}\nE F`, double: n => `cat <<"EOF"\n${make(n)}\nEOF`,
      backslash: n => `cat <<\\EOF\n${make(n)}\nEOF`, second: n => `cat <<A; cat <<B\nA\n${make(n)}\nB`, endless: n => `cat <<EOF\n${make(n)}`, indented: n => `cat <<EOF\n\tEOF\n${make(n)}\nEOF`,
      spaced: n => `cat <<EOF\nEOF \n${make(n)}\nEOF`, joined: n => `cat <<EOF\nx\\\nEOF\n${make(n)}\nEOF`, inside: n => `cat <<EOF\nxEOF\n${make(n)}\nEOF`,
      string: n => `echo "\n${make(n)}\n"`, literal: n => `echo '\n${make(n)}\n'`, dollar: n => `echo $'it\\'s\n${make(n)}\n'`, inner: n => `echo "$(echo "\n${make(n)}\n")"`,
      open: n => `X="${make(n)} && $(true; true)"`, escaped: n => `X="a\\" ${make(n)} \\""`, array: n => `A=(\n${make(n)}\n)`,
      process: n => `cat <(true) ${make(n)}`, value: n => `X=a\\ mkdir echo ${s.temp}/${n}`, marks: n => `mkdir ${s.temp}/\\"${n}\\"`, exclamation: n => `mkdir "${s.temp}/"!${n}`,
      redirection: n => `echo "$(echo "x > ${s.temp}/${n}")"`, arrow: n => `echo "\\" > ${s.temp}/${n} \\""`, sign: n => `echo a \\> ${s.temp}/${n}`, operand: n => `sort > "out" ${s.temp}/${n}`,
      _: () => `cd ${s.temp}; echo > 'other'`, suffix: n => `D=${s.temp}/${n}; echo > 'a'D`,
    }
    const ran = {
      'after-document': n => `cat <<EOF\nit's "\nEOF\n${make(n)}`, 'after-tab': n => `cat <<-EOF\n\tx\n\tEOF\n${make(n)}`, 'after-single': n => `cat <<'EOF'\nx\\\nEOF\n${make(n)}`,
      'after-backslash': n => `cat <<\\EOF\nx\nEOF\n${make(n)}`, 'after-chain': n => `true && true\n${make(n)}\ntrue`, 'after-words': n => `echo "if" ";" "\n"; ${make(n)}`,
      'after-even': n => `cat <<EOF\nx\\\\\nEOF\n${make(n)}`, 'after-commit': n => `git commit -m "$(cat <<'EOF'\nit's "x\nEOF\n)"\n${make(n)}`,
      'after-string': n => `cat <<< word\n${make(n)}`, 'to-document': n => `cat > ${s.temp}/${n} <<EOF\nx\nEOF`, 'line-of-document': n => `cat <<EOF && ${make(n)}\nx\nEOF`,
      'last-line': n => `cd ${s.temp} &&\nmkdir ${n} # note\n`, 'before-pipe': n => `cd ${s.temp} && mkdir ${n} | cat`,
      'two-lines': n => `mkdir \\\n${s.temp}/${n}`, 'after-errors': n => `cd ${s.temp} && ls 2>&1 && mkdir ${n}`, 'in-if': n => `if true; then true; fi; ${make(n)}`, 'after-group': n => `false && (true)\n${make(n)}\ntrue`, 'after-function': n => `f() { true; }; { ${make(n)}; }`,
      'after-exit': n => `test -d x && exit 1; ${make(n)}`, 'after-block': n => `if false; then exit 1; fi; ${make(n)}`, 'after-pipe': n => `test -d x && exit 1; true | cat; ${make(n)}`, 'after-loop': n => `for i in 1; do test -d x && exit 1; done; ${make(n)}`, 'after-return': n => `test -d x && return 12; ${make(n)}`, 'after-subshell': n => `(exit 1); ${make(n)}`, 'after-exec': n => `exec 2>&1 3>> "log" < /dev/null; ${make(n)}`, 'after-word': n => `echo exit exec true; ${make(n)}`, 'after-not': n => `! false; ${make(n)}`, 'not-equal': n => `[ a != b ] && ${make(n)}`, 'in-substitution': n => `D=$(true; ${make(n)} ; true)`, 'after-list': n => `true & ${make(n)}`, 'in-list': n => `${make(n)} & true`,
      'loop-list': n => `for i in $(ls > ${s.temp}/${n}); do true; done`,
    }
    const all = { ...skipped, ...ran }
    assert.deepEqual(marked(s, Object.keys(all), Object.entries(all).map(([name, command]) => [command(name)])), Object.keys(ran).sort())
  } finally { s.cleanup() }
})

test('a path that mktemp stored in a variable counts only when a command of its own prints the variable', () => {
  const s = sandbox()
  try {
    const made = name => `D=$(mktemp -d "${s.temp}/${name}.XXXXXX")`
    const printed = { bare: 'echo $D', quoted: 'echo "$D"', braced: 'echo "${D}"', printf: `printf '%s\\n' "$D"`, double: 'printf "%s\\n" $D', chained: 'true && echo $D' }
    // Each prints nothing of its own, so the line that fits is the folder of another session.
    const list = name => `ls -d ${s.temp}/${name}.*`
    const silent = {
      removed: `rm -rf "$D"; ${list('removed')}`, listed: list('listed'), found: `rm -rf "$D"; find ${s.temp} -name "found.*"`,
      file: `echo "$D" > file; rm -rf "$D"; ${list('file')}`, piped: `echo "$D" | wc -l; rm -rf "$D"; ${list('piped')}`,
      literal: `echo '$D'; ${list('literal')}`, longer: `echo "made $D"; ${list('longer')}`,
      block: `if false; then\necho $D\nfi\n${list('block')}`, subshell: `(echo $D) > file; ${list('subshell')}`,
      twice: `D=/other; echo $D; ${list('twice')}`, background: `& echo $D; ${list('background')}`,
    }
    const path = name => `${s.temp}/${name}.A1b2C3`
    const early = 'early', stored = 'stored', local = 'local', chained = 'continued', more = 'more'
    const folders = [...Object.keys(printed), ...Object.keys(silent), early, stored, local, chained, more].map(name => `${name}.A1b2C3`)
    assert.deepEqual(marked(s, folders, [
      ...Object.keys(printed).map(name => [`${made(name)}; ${printed[name]}`, path(name)]),
      ...Object.keys(silent).map(name => [`${made(name)}${silent[name].startsWith('&') ? ' ' : '; '}${silent[name]}`, path(name)]),
      [`test -e /nope &&\n  ${made(chained)} &&\n  echo "$D"\n${list(chained)}`, path(chained)],
      [`echo $D; ${made(early)}; ${list(early)}`, path(early)],
      // mktemp wrote the path to a file, or into a variable that only its command or its subshell sees.
      [`D=$(mktemp -d "${s.temp}/${stored}.XXXXXX" > file); echo $D; ${list(stored)}`, path(stored)],
      // A command that the script does not know can print another path into it.
      [`D=$(mktemp -d "${s.temp}/${more}.XXXXXX"; eval "$x"); echo $D; ${list(more)}`, path(more)],
      [`(D=$(mktemp -d "${s.temp}/${local}.XXXXXX" ) ); echo $D; ${list(local)}`, path(local)],
      [`D=$(mktemp -d "${s.temp}/${local}.XXXXXX" ) true $(true); echo $D; ${list(local)}`, path(local)],
    ]), Object.keys(printed).map(name => `${name}.A1b2C3`).sort())
  } finally { s.cleanup() }
})

test('no printed path counts when more paths fit the template than mktemp commands printed one', () => {
  const s = sandbox()
  try {
    const make = name => `mktemp -d ${s.temp}/${name}.XXXXXX`
    const list = name => `ls -d ${s.temp}/${name}.*`
    const both = name => `${s.temp}/${name}.A1b2C3\n${s.temp}/${name}.D4e5F6\n`
    const one = name => `${s.temp}/${name}.A1b2C3\n`
    const own = ['two.A1b2C3', 'two.D4e5F6', 'stored.A1b2C3', 'stored.D4e5F6', 'again.A1b2C3', 'errors.A1b2C3', 'merged.A1b2C3', 'longer.A1b2C3', 'template.A1b2C3', 'part.A1b2C3', 'option.A1b2C3', 'attached.A1b2C3']
    const unknown = ['echoed', 'listed'].flatMap(name => [`${name}.A1b2C3`, `${name}.D4e5F6`])
    const silent = ['redirected', 'piped', 'block', 'group', 'captured', 'relative', 'plain', 'labelled', 'line', 'joined', 'null', 'exec', 'other', 'unknown', 'a-end', 'prefix', 'short', 'chosen', 'separate'].map(name => `${name}.A1b2C3`)
    assert.deepEqual(marked(s, [...own, ...unknown, ...silent], [
      [`${make('two')}; ${make('two')}`, both('two')],
      [`A=$(${make('stored')}); B=$(${make('stored')}); echo $A; echo $B`, both('stored')],
      // A listing that shows only the path mktemp printed adds none.
      [`${make('again')}; ${list('again')}`, one('again') + one('again')],
      [`${make('errors')} 2>/dev/null`, one('errors')],
      [`exec 2>&1; ${make('merged')}`, one('merged')],
      // A longer name, the template itself and a name that only ends like one are no made paths.
      [`${make('longer')}; cat log`, `${one('longer')}${s.temp}/longer.D4e5F6G7\n`],
      [`${make('template')}; cat log`, `${one('template')}${s.temp}/template.XXXXXX\n`],
      [`${make('part')}; cat log`, `${one('part')}${s.temp}/a-part.D4e5F6\n`],
      [`mktemp -d -p ${s.temp} option.XXXXXX`, one('option')],
      [`mktemp -d -p${s.temp} attached.XXXXXX`, one('attached')],
      // On macOS -t makes prefix.XXXXXX.<random>, and --tmpdir names the folder, so the listed folder is another one.
      [`mktemp -d -t prefix.XXXXXX; ${list('prefix')}`, `/elsewhere/prefix.XXXXXX.Zz9Yy8\n${one('prefix')}`],
      [`mktemp -dt short.XXXXXX; ${list('short')}`, `/elsewhere/short.XXXXXX.Zz9Yy8\n${one('short')}`],
      [`mktemp -d --tmpdir=/elsewhere chosen.XXXXXX; ${list('chosen')}`, one('chosen')],
      [`mktemp -d --tmpdir separate.XXXXXX; ${list('separate')}`, one('separate')],
      [`D=$(${make('echoed')}); echo "$D"; ${list('echoed')}`, both('echoed')],
      // The template is of another or an unknown folder, or of another name.
      [`mktemp -d /elsewhere/other.XXXXXX; ${list('other')}`, one('other')],
      [`mktemp -d $T/unknown.XXXXXX; ${list('unknown')}`, one('unknown')],
      [`${make('end')}; ${list('a-end')}`, one('a-end')],
      [`${make('listed')}; ${list('listed')}`, both('listed')],
      // These mktemp commands print nothing, or may not have run, so the one path is of another session.
      [`${make('redirected')} > file; rm -rf "$(cat file)"; ${list('redirected')}`, one('redirected')],
      [`${make('piped')} | xargs rm -rf; ${list('piped')}`, one('piped')],
      [`if false; then\n${make('block')}\nfi\n${list('block')}`, one('block')],
      [`{ ${make('group')}; } > file; ${list('group')}`, one('group')],
      [`D=$(true; ${make('captured')} ); ${list('captured')}`, one('captured')],
      // mktemp printed a relative path, and the listing the full path of another folder.
      [`cd ${s.temp}; mktemp -d ./relative.XXXXXX; rm -rf ./relative.Zz9Yy8; ls -d "$PWD"/relative.*`, `./relative.Zz9Yy8\n${one('relative')}`],
      [`cd ${s.temp}; mktemp -d plain.XXXXXX; rm -rf plain.Zz9Yy8; ls -d "$PWD"/plain.*`, `plain.Zz9Yy8\n${one('plain')}`],
      // The path that mktemp made does not stand alone on its line.
      [`D=$(${make('labelled')}); printf "folder: "; echo $D; rm -rf $D; ${list('labelled')}`, `folder: ${s.temp}/labelled.Zz9Yy8\n${one('labelled')}`],
      [`test -e /nope &&\n${make('line')}\n${list('line')}`, one('line')],
      [`${make('joined')} \\\n| xargs rm -rf\n${list('joined')}`, one('joined')],
      [`${make('null')} \\\n> /dev/null\n${list('null')}`, one('null')],
      [`exec 3>&1 >/dev/null; ${make('exec')}; ${list('exec')} >&3`, one('exec')],
    ]), own.sort())
  } finally { s.cleanup() }
})

test('an image that only the output names counts when the build is the whole call', () => {
  const s = sandbox()
  try {
    const builds = {
      alone: 'docker build -t mine:1 . # note\n', document: 'docker build -t mine:1 - <<EOF\nFROM scratch\nEOF',
      loop: 'docker build -t mine:1 . && for f in logs/*.log; do cat "$f"; done', condition: 'docker build . ; if true; then cat log; fi', background: 'docker build . & cat log',
      skipped: 'true || docker build -t skipped:x .', shift: 'docker build --build-arg N=$((1<<20)) -t mine:1 .\ncat log',
    }
    const names = Object.keys(builds)
    const id = name => String(names.indexOf(name) + 1).repeat(64)
    writeFileSync(join(s.root, 'tagged.jsonl'), names.map(name => JSON.stringify({ ID: `sha256:${id(name)}`, Repository: name, Tag: 'x', CreatedAt: dockerAt(firstSecond()), Size: '1MB', Containers: '0' })).join('\n') + '\n')
    const transcript = join(s.root, 't.jsonl')
    writeFileSync(transcript, names.flatMap(name => toolLines(name, 'Bash', { command: builds[name] }, `#5 writing image sha256:${id(name)}`)).join('\n') + '\n')
    const out = s.runInventory('--docker', '--transcript', transcript, '--json')
    assert.equal(out.status, 0, out.stderr)
    assert.deepEqual(JSON.parse(out.stdout).docker.images.filter(i => i.own).map(i => i.name), ['alone:x', 'document:x'])
  } finally { s.cleanup() }
})

test('sources, failed calls, pre-existing paths, other repositories and other folders are no record', () => {
  const s = sandbox()
  try {
    const transcript = join(s.root, 't.jsonl')
    const later = new Date(Date.now() + 60_000).toISOString()
    const other = join(s.root, 'other-repo')
    writeFileSync(transcript, [
      ...toolLines('t1', 'Bash', { command: `cp -r ${s.temp}/busy-task.Ef34Gh ${s.temp}/copy-of-busy` }),
      ...toolLines('t2', 'Bash', { command: `mkdir ${s.temp}/old-task.Ab12Cd` }, 'mkdir: File exists', undefined, true),
      ...toolLines('t3', 'Bash', { command: `touch ${s.temp}/note.txt` }, '', later),
      ...toolLines('t4', 'Bash', { command: `git -C ${other} branch loose-branch` }),
      ...toolLines('t5', 'Bash', { command: 'docker run --name never img' }, 'docker: Error response from daemon: Conflict. The container name "/never" is already in use.'),
      ...toolLines('t6', 'Bash', { command: `cd ${s.repo} && git branch loose-branch` }, '', later),
      // mkdir after || runs only when the left side failed, and the call succeeded.
      ...toolLines('t7', 'Bash', { command: `true || mkdir ${s.temp}/busy-task.Ef34Gh` }),
      ...toolLines('t8', 'Bash', { command: `test -d x && mkdir ${s.temp}/old-task.Ab12Cd; echo done` }),
      ...toolLines('t10', 'Bash', { command: `false && mkdir ${s.temp}/busy-task.Ef34Gh || true` }),
      // A build whose RUN step prints another image's id before the real last image line.
      ...toolLines('t11', 'Bash', { command: 'docker build .' }, `#5 writing image sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n#6 writing image sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb`),
      // A call whose result never came.
      JSON.stringify({ type: 'assistant', timestamp: startOfCalls(), message: { role: 'assistant', content: [{ type: 'tool_use', id: 't9', name: 'Bash', input: { command: `touch ${s.temp}/note.txt` } }] } }),
    ].join('\n') + '\n')
    const sessionDir = join(s.root, 'shared', 'sess-1', 'scratchpad')
    mkdirSync(join(sessionDir, 'x'), { recursive: true })
    const out = s.runInventory('--repo', s.repo, '--dir', s.temp, '--dir', sessionDir, '--docker', '--transcript', transcript, '--session', 'sess-1', '--json')
    assert.equal(out.status, 1, 'no transcript for sess-1 under the test home')
    // Two images the build output names: only the last image line is the one the build wrote.
    writeFileSync(join(s.root, 'tagged.jsonl'), [{ ID: 'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', Repository: 'spoof', Tag: 'x' }, { ID: 'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb', Repository: 'real', Tag: 'x' }].map(i => JSON.stringify({ CreatedAt: '2020-01-01 00:00:00 +0000 UTC', Size: '1MB', Containers: '0', ...i })).join('\n') + '\n')
    const report = JSON.parse(s.runInventory('--repo', s.repo, '--dir', s.temp, '--dir', sessionDir, '--docker', '--transcript', transcript, '--json').stdout)
    assert.equal(report.docker.images.find(i => i.name === 'spoof:x').own, null, 'named only by an earlier line of the build output')
    assert.notEqual(report.docker.images.find(i => i.name === 'real:x').own, null, 'the last image line of a lone build')
    assert.ok(report.dirs.every(d => d.entries.every(e => e.own === null)), JSON.stringify(report.dirs))
    assert.equal(report.repos[0].branches.find(b => b.name === 'loose-branch').own, null)
    assert.equal(report.docker.containers.find(c => c.name === 'never').own, null)
  } finally { s.cleanup() }
})
