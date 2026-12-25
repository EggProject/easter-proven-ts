// node run-group.mjs <seconds> <command> [arguments...]
// Runs a command in a process group of its own and ends the whole group when the command ends, when the time is over or
// when this program itself is ended, also by SIGKILL. A process that leaves the group is not reached.
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createReadStream } from 'node:fs'
import { setTimeout as sleep } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'

const WATCHER = '--watcher'
const PIPE = 3 // the first file descriptor behind the standard ones
const MILLISECONDS = 1000
const LONGEST_SECONDS = 2_147_483 // setTimeout() ends a longer time at once
const TIME_OVER = 124 // as timeout of the GNU coreutils
const ENDED_BY_SIGNAL = 128
// The command takes the place of this shell, which waits until the watcher knows the group. So no moment is left in which
// the command runs and nobody would end it. The shell also says why a command cannot be started, and gives 126 or 127.
// The pipe is closed in a step of its own: the sh of macOS hands a copy to the command when both stand in one.
const GATE = 'read -r go <&3 && exec 3<&- && exec "$@"'
const ROUND_MS = 10
const ROUNDS = 100 // Linux finds an ended process until its parent has read its status, and some parents never do

const [role, ...rest] = process.argv.slice(2)

// On macOS the signal misses a child that is forked while it goes through the group, so it is sent until the group is
// empty. The identifier of the group is not given out again while a process is left in it.
async function endGroup(group) {
  for (let round = 0; round < ROUNDS; round++) {
    try { process.kill(-group, 'SIGKILL') } catch { return }
    await sleep(ROUND_MS)
  }
}

// Stands outside the group. Its pipe closes when the outer program is ended in any way, and then it ends the group.
function watch() {
  let group = ''
  createReadStream(null, { fd: PIPE }).on('data', data => { group += data }).on('error', () => {}).on('close', () => { if (group) endGroup(Number(group)) })
}

async function start(seconds, command) {
  const watcher = spawn(process.execPath, [fileURLToPath(import.meta.url), WATCHER], { detached: true, stdio: ['ignore', 'ignore', 'ignore', 'pipe'] })
  await once(watcher, 'spawn') // without a watcher the command does not start
  const shell = spawn('/bin/sh', ['-c', GATE, 'sh', ...command], { detached: true, stdio: ['inherit', 'inherit', 'inherit', 'pipe'] })
  await once(shell, 'spawn')
  for (const { stdio } of [watcher, shell]) stdio[PIPE].on('error', () => {}) // somebody else ended it
  const ended = once(shell, 'exit').then(([code]) => code ?? ENDED_BY_SIGNAL)
  watcher.stdio[PIPE].write(String(shell.pid))
  shell.stdio[PIPE].write('go\n')
  const limit = new AbortController()
  process.exitCode = await Promise.race([ended, sleep(Number(seconds) * MILLISECONDS, TIME_OVER, { signal: limit.signal })])
  limit.abort()
  await endGroup(shell.pid)
  watcher.kill('SIGKILL')
}

if (role === WATCHER) watch()
else if (Number(role) > 0 && Number(role) <= LONGEST_SECONDS && rest.length > 0) await start(role, rest)
else {
  console.error('usage: node run-group.mjs <seconds> <command> [arguments...]')
  process.exitCode = 2
}
