import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { once } from 'node:events'
import { test } from 'node:test'
import { setTimeout as sleep } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

const SCRIPT = fileURLToPath(new URL('../run-group.mjs', import.meta.url))
const BACKGROUND = 'sleep 60 & echo $!' // ends by itself when the script under test does not end it
const LONGEST_RUN_MS = 20_000 // a script that does not come to its end fails its test, and does not hold it up
const run = (seconds, ...command) => spawnSync(process.execPath, [SCRIPT, seconds, ...command], { encoding: 'utf8', timeout: LONGEST_RUN_MS, killSignal: 'SIGKILL' })

const isRunning = pid => {
  try { return process.kill(pid, 0) } catch { return false }
}

// A process that was ended stays visible until its parent has read its status.
async function assertEnded(output) {
  const pid = Number(output.trim())
  assert.ok(pid > 1, `no process identifier in ${JSON.stringify(output)}`)
  for (let attempt = 0; attempt < 50 && isRunning(pid); attempt++) await sleep(100)
  assert.equal(isRunning(pid), false)
}

test('a background process ends with the command, whose status is kept', async () => {
  for (const status of [0, 3]) {
    const result = run('30', 'sh', '-c', `${BACKGROUND}; exit ${status}`)
    assert.equal(result.status, status)
    await assertEnded(result.stdout)
  }
})

test('a background process that ignores the hangup signal ends too', async () => {
  await assertEnded(run('30', 'sh', '-c', 'nohup sleep 60 >/dev/null 2>&1 & echo $!').stdout)
})

test('the time limit ends the command and its background process with status 124, also when they are stopped', async () => {
  for (const last of ['wait', 'kill -STOP 0']) {
    const result = run('1', 'sh', '-c', `${BACKGROUND}; ${last}`)
    assert.equal(result.status, 124)
    await assertEnded(result.stdout)
  }
})

test('a signal that the command sends to its own group takes neither its status nor its end away', async () => {
  for (const signal of ['HUP', 'INT', 'QUIT', 'TERM', 'USR1', 'USR2', 'ALRM', 'TSTP']) {
    // The background process ignores the signal, because its shell ignored it when the process started.
    const result = run('30', 'sh', '-c', `trap '' ${signal}; ${BACKGROUND}; trap 'exit 3' ${signal}; kill -${signal} 0; wait`)
    await assertEnded(result.stdout)
    assert.equal(result.status, 3, signal)
  }
})

test('a command that is ended by a signal gives 128', () => {
  assert.equal(run('30', 'sh', '-c', 'kill -KILL $$').status, 128)
})

test('the group ends when the command ends the script', async () => {
  const result = run('30', 'sh', '-c', 'sleep 60 >/dev/null 2>&1 & echo $!; kill -KILL $PPID; wait')
  assert.equal(result.signal, 'SIGKILL')
  await assertEnded(result.stdout)
})

test('the group ends when the script itself is ended by SIGKILL', async () => {
  const outer = spawn(process.execPath, [SCRIPT, '30', 'sh', '-c', `${BACKGROUND}; wait`], { stdio: ['ignore', 'pipe', 'inherit'] })
  const [output] = await once(outer.stdout, 'data')
  outer.kill('SIGKILL')
  await assertEnded(String(output))
})

test('a command that cannot be started gives the reason and 127, a wrong call the usage and 2', () => {
  const notStarted = run('30', 'no-such-command-of-this-test')
  assert.equal(notStarted.status, 127)
  assert.match(notStarted.stderr, /no-such-command-of-this-test: not found/)
  for (const wrong of [[], ['30'], ['sh', 'ls'], ['0', 'true'], ['2147484', 'true']]) {
    const result = run(...wrong)
    assert.equal(result.status, 2)
    assert.match(result.stderr, /usage: node run-group\.mjs <seconds> <command>/)
  }
})

const linesOf = mark => spawnSync('ps', ['-axwwo', 'command'], { encoding: 'utf8' }).stdout.split('\n').filter(line => line.includes(mark))

test('a child that is forked while the group ends does not stay behind', async () => {
  const mark = `forked-of-test-${process.pid}`
  const children = 'i=0; while [ $i -lt 200 ]; do (sleep 5; :) & i=$((i + 1)); done; wait' // each one has the mark in its command line
  const RUNS = 10 // in one run alone the signal often reaches every child
  await Promise.all(Array.from({ length: RUNS }, () => once(spawn(process.execPath, [SCRIPT, '0.3', 'sh', '-c', children, mark], { stdio: 'ignore' }), 'exit')))
  assert.deepEqual(linesOf(mark), [])
})

test('the command does not run when the script is ended before the watcher knows the group', async () => {
  const mark = `early-of-test-${process.pid}`
  // The script sends the identifier of the group with its first write.
  const endAtFirstWrite = `data:text/javascript,${encodeURIComponent("import { Socket } from 'node:net'; Socket.prototype.write = () => process.kill(process.pid, 'SIGKILL')")}`
  const result = spawnSync(process.execPath, ['--import', endAtFirstWrite, SCRIPT, '30', 'sh', '-c', 'sleep 5; :', mark], { stdio: 'ignore' })
  assert.equal(result.signal, 'SIGKILL')
  for (let attempt = 0; attempt < 30 && linesOf(mark).length > 0; attempt++) await sleep(100) // shorter than the command would run
  assert.deepEqual(linesOf(mark), [])
})

test('a process that leaves the group does not hold the script', () => {
  const started = Date.now()
  assert.equal(run('30', 'sh', '-c', 'set -m; sleep 10 </dev/null >/dev/null 2>&1 &').status, 0)
  assert.ok(Date.now() - started < 8000)
})
