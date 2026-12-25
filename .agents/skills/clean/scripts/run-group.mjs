// node run-group.mjs <seconds> <command> [arguments...]
// Runs a command in a process group of its own and ends the whole group when the command ends, when the time is over or
// when this program itself is ended, also by SIGKILL. A process that leaves the group is not reached.
import { spawn } from 'node:child_process'
import { createReadStream, writeSync } from 'node:fs'
import { constants } from 'node:os'
import { fileURLToPath } from 'node:url'

const LEADER = '--leader'
const PIPE = 3 // the first file descriptor behind the standard ones
const MILLISECONDS = 1000
const LONGEST_SECONDS = 2_147_483 // setTimeout() ends a longer time at once
const NO_STATUS = 1
const TIME_OVER = 124 // as timeout of the GNU coreutils
const NOT_STARTED = 127 // as a shell
const ENDED_BY_SIGNAL = 128
// No program can handle the first two. The others report an error in the program itself, and Node cannot go on after one.
const NOT_HANDLED = ['SIGKILL', 'SIGSTOP', 'SIGBUS', 'SIGFPE', 'SIGILL', 'SIGSEGV']

const [role, ...rest] = process.argv.slice(2)

// The leader of the group starts the command. Its pipe to the outer program closes when that one ends in any way.
function lead([seconds, command, ...commandArguments]) {
  const end = (status, reason = '') => {
    try { writeSync(PIPE, JSON.stringify({ status, reason })) } catch { /* the outer program is gone, the group has to end all the same */ }
    process.kill(0, 'SIGKILL') // 0 is the group of the sender: no identifier is named, so none can be a reused one
  }
  // A command can send a signal to its whole group (kill 0). The leader stays: without it nothing would end the rest.
  for (const signal of Object.keys(constants.signals)) if (!NOT_HANDLED.includes(signal)) process.on(signal, () => {})
  createReadStream(null, { fd: PIPE }).on('data', () => {}).on('end', () => end(NO_STATUS)).on('error', () => end(NO_STATUS))
  setTimeout(() => end(TIME_OVER), Number(seconds) * MILLISECONDS)
  // The outer program prints the reason: a terminal or a pipe that takes nothing more would hold the leader here.
  const notStarted = error => end(NOT_STARTED, error.message)
  try {
    spawn(command, commandArguments, { stdio: 'inherit' }).on('error', notStarted).on('exit', code => end(code ?? ENDED_BY_SIGNAL))
  } catch (startError) { notStarted(startError) }
}

function start(seconds, command) {
  const leader = spawn(process.execPath, [fileURLToPath(import.meta.url), LEADER, seconds, ...command], { detached: true, stdio: ['inherit', 'inherit', 'inherit', 'pipe'] })
  let report = ''
  leader.stdio[PIPE].on('data', data => { report += data })
  leader.on('close', () => {
    // Without a report the command ended its leader (kill -9 $PPID), and the rest of the group goes on. Its identifier is
    // not given out again while a process is left in the group.
    if (report === '') try { process.kill(-leader.pid, 'SIGKILL') } catch { /* nothing is left */ }
    const { status, reason } = report === '' ? { status: NO_STATUS } : JSON.parse(report)
    process.exitCode = status
    if (reason) console.error(reason)
  })
}

if (role === LEADER) lead(rest)
else if (Number(role) > 0 && Number(role) <= LONGEST_SECONDS && rest.length > 0) start(role, rest)
else {
  console.error('usage: node run-group.mjs <seconds> <command> [arguments...]')
  process.exitCode = 2
}
