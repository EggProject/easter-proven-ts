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

test('the time limit ends the command and its background process with status 124', async () => {
  const result = run('1', 'sh', '-c', `${BACKGROUND}; wait`)
  assert.equal(result.status, 124)
  await assertEnded(result.stdout)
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

test('the group ends when the command ends its leader', async () => {
  const result = run('30', 'sh', '-c', 'sleep 60 >/dev/null 2>&1 & echo $!; kill -KILL $PPID')
  assert.equal(result.status, 1)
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
  assert.match(notStarted.stderr, /no-such-command-of-this-test ENOENT/)
  for (const wrong of [[], ['30'], ['sh', 'ls'], ['0', 'true'], ['2147484', 'true']]) {
    const result = run(...wrong)
    assert.equal(result.status, 2)
    assert.match(result.stderr, /usage: node run-group\.mjs <seconds> <command>/)
  }
})

test('the reason why a command cannot be started waits for a full pipe', () => {
  // 65536 bytes fill the pipe, and nobody reads it before the script had the time to write its message.
  const shell = '(head -c 65536 /dev/zero; "$0" "$1" 30 no-such-command-of-this-test 2>&1; echo $?) | (sleep 2; tr -d "\\0")'
  const result = spawnSync('sh', ['-c', shell, process.execPath, SCRIPT], { encoding: 'utf8', timeout: LONGEST_RUN_MS, killSignal: 'SIGKILL' })
  assert.match(result.stdout, /no-such-command-of-this-test ENOENT\n127\n$/)
})
