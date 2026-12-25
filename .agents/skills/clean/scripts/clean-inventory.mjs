#!/usr/bin/env node
// Read-only inventory of the leftovers an agent may have to clean up: linked
// worktrees and local branches of the given repositories, the entries of the
// given folders, and the Docker objects that are not in use. It never deletes
// anything: the agent decides what is its own and removes it by exact name.
// With --session or --transcript it also reads the agent's transcripts (Claude Code
// JSONL, the subagents' too) and marks every listed object that a recorded tool call
// created: that call is the record that the object is the agent's own.
import { spawnSync } from 'node:child_process'
import { constants } from 'node:buffer'
import { closeSync, existsSync, lstatSync, openSync, readdirSync, readFileSync, readlinkSync, readSync, realpathSync } from 'node:fs'
import { homedir, tmpdir } from 'node:os'
import { basename, dirname, join, resolve } from 'node:path'

const usage = `usage: node scripts/clean-inventory.mjs [options]
  --repo <checkout>   list the linked worktrees and local branches of this repository, repeatable
  --dir <folder>      list the entries of this folder (temp folder, scratchpad), repeatable
  --docker            list Docker images, dangling ones marked, and containers that are not running
  --before <file>     compare with an earlier --json output: print what is gone and what is new
  --session <id>      read this Claude Code session's transcript and its subagents' to mark
                      what the session created (own=yes); current means $CLAUDE_CODE_SESSION_ID; repeatable
  --transcript <file> read this JSONL transcript (and its subagents folder) the same way, repeatable
  --json              print structured output
  --help              show this help
A leading ~ in a path means the home directory. Exit codes: 0 listed, 1 a listing failed, 2 usage error.
`

const DAY_MS = 86_400_000

// Git sets such variables for some hooks, and with one of them it answers for the repository, the worktree or the index
// that the variable names, whatever folder its -C names.
for (const name of ['GIT_DIR', 'GIT_COMMON_DIR', 'GIT_WORK_TREE', 'GIT_INDEX_FILE']) delete process.env[name]

function parseArgs(args) {
  const opt = { repos: [], dirs: [], docker: false, json: false, help: false, sessions: [], transcripts: [] }
  for (let i = 0; i < args.length; i++) {
    const a = args[i]
    if (a === '--help' || a === '-h') opt.help = true
    else if (a === '--docker') opt.docker = true
    else if (a === '--json') opt.json = true
    else if (['--repo', '--dir', '--before', '--session', '--transcript'].includes(a)) {
      const value = args[++i]
      if (!value || value.startsWith('--')) throw new Error(`${a} requires a value`)
      if (a === '--repo') opt.repos.push(expand(value))
      else if (a === '--dir') opt.dirs.push(expand(value))
      else if (a === '--session') opt.sessions.push(value)
      else if (a === '--transcript') opt.transcripts.push(expand(value))
      else opt.before = expand(value)
    } else throw new Error(`unknown argument: ${a}`)
  }
  if (!opt.help && !opt.repos.length && !opt.dirs.length && !opt.docker) throw new Error('nothing to list: give --repo, --dir or --docker')
  return opt
}

function expand(path) {
  return path === '~' ? homedir() : path.startsWith('~/') ? join(homedir(), path.slice(2)) : path
}

function run(command, args) {
  const result = spawnSync(command, args, { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 })
  if (result.error) return { missing: result.error.code === 'ENOENT', status: null, stdout: '', stderr: String(result.error.message) }
  return { missing: false, status: result.status, stdout: result.stdout, stderr: result.stderr }
}

// The folder behind a .. depends on the links before it, as for mkdir. The native version asks the operating system,
// while the other one of Node 26.0.0 takes each .. out of the text.
function real(path) {
  try { return realpathSync.native(path) } catch { return path }
}

// Working directories of every process the user can see; null when lsof is not available.
function processDirectories() {
  const out = run('lsof', ['-n', '-w', '-d', 'cwd', '-Fpn'])
  if (out.missing || (!out.stdout && out.status !== 0)) return null
  const dirs = []
  let pid = null
  for (const line of out.stdout.split('\n')) {
    if (line.startsWith('p')) pid = Number(line.slice(1))
    else if (line.startsWith('n') && pid !== null) dirs.push({ pid, dir: line.slice(1) })
  }
  return dirs
}

function usersOf(path, dirs) {
  if (dirs === null) return null
  const target = real(path)
  return [...new Set(dirs.filter(d => d.dir === target || d.dir.startsWith(target + '/')).map(d => d.pid))].sort((x, y) => x - y)
}

function worktrees(repo, dirs) {
  const out = run('git', ['-C', repo, 'worktree', 'list', '--porcelain', '-z'])
  if (out.status !== 0) throw new Error(`git worktree list failed in ${repo}: ${out.stderr.trim()}`)
  const records = []
  let current = null
  for (const field of out.stdout.split('\0')) {
    if (field === '') { if (current) records.push(current); current = null; continue }
    const space = field.indexOf(' ')
    const label = space === -1 ? field : field.slice(0, space)
    const value = space === -1 ? true : field.slice(space + 1)
    if (label === 'worktree') current = { path: value, branch: null, head: null, detached: false, locked: false, prunable: false }
    else if (!current) continue
    else if (label === 'HEAD') current.head = value
    else if (label === 'branch') current.branch = String(value).replace(/^refs\/heads\//, '')
    else if (label === 'detached') current.detached = true
    else if (label === 'locked') current.locked = value
    else if (label === 'prunable') current.prunable = value
    else if (label === 'bare') current.bare = true
  }
  if (current) records.push(current)
  // The first record is the main worktree, which git worktree remove cannot remove.
  return records.slice(1).map(w => ({ ...w, changes: w.prunable ? null : changes(w.path), inUse: usersOf(w.path, dirs) }))
}

function changes(path) {
  // Without --no-optional-locks, status may take index.lock to refresh the index, which can
  // make a git command of another session working in that worktree fail.
  const out = run('git', ['--no-optional-locks', '-C', path, 'status', '--porcelain', '--untracked-files=all'])
  return out.status === 0 ? out.stdout.split('\n').filter(Boolean).length : null
}

function branches(repo) {
  const out = run('git', ['-C', repo, 'for-each-ref', '--format=%(refname:short)%00%(worktreepath)', 'refs/heads'])
  if (out.status !== 0) throw new Error(`git for-each-ref failed in ${repo}: ${out.stderr.trim()}`)
  return out.stdout.split('\n').filter(Boolean).map(line => {
    const [name, worktree] = line.split('\0')
    return { name, worktree: worktree || null }
  })
}

// An entry that cannot be read, or that another session removes meanwhile, is listed with
// its error instead of ending the listing.
function entries(dir, dirs, now) {
  let names
  try { names = readdirSync(dir).sort() } catch (error) { return { dir, error: error.code === 'ENOENT' ? 'missing' : error.code, entries: [] } }
  return {
    dir,
    entries: names.map(name => {
      const path = join(dir, name)
      let stat
      try { stat = lstatSync(path) } catch (error) { return { path, error: error.code } }
      const type = stat.isSymbolicLink() ? 'link' : stat.isDirectory() ? 'dir' : 'file'
      return { path, type, created: stat.birthtime.toISOString(), modified: stat.mtime.toISOString(), ageDays: Math.floor((now - stat.mtimeMs) / DAY_MS), inUse: type === 'dir' ? usersOf(path, dirs) : null }
    }),
  }
}

function jsonLines(text) {
  return text.split('\n').filter(Boolean).map(line => JSON.parse(line))
}

// docker image ls hides dangling images by default, and --all would add intermediate layers,
// so the tagged and the dangling images are two listings.
function docker() {
  const tagged = run('docker', ['image', 'ls', '--no-trunc', '--format', 'json'])
  if (tagged.missing || tagged.status !== 0) return { available: false, reason: tagged.stderr.trim(), images: [], containers: [] }
  const dangling = run('docker', ['image', 'ls', '--filter', 'dangling=true', '--no-trunc', '--format', 'json'])
  if (dangling.status !== 0) return { available: false, reason: dangling.stderr.trim(), images: [], containers: [] }
  const containers = run('docker', ['container', 'ls', '--all', '--no-trunc', '--format', 'json'])
  if (containers.status !== 0) return { available: false, reason: containers.stderr.trim(), images: [], containers: [] }
  const image = isDangling => i => ({ id: i.ID, name: isDangling ? null : `${i.Repository}:${i.Tag}`, dangling: isDangling, created: i.CreatedAt, size: i.Size, containers: i.Containers })
  return {
    available: true,
    images: [...jsonLines(tagged.stdout).map(image(false)), ...jsonLines(dangling.stdout).map(image(true))],
    containers: jsonLines(containers.stdout).filter(c => c.State !== 'running').map(c => ({ id: c.ID, name: c.Names, state: c.State, created: c.CreatedAt, image: c.Image })),
  }
}

// --- Ownership from transcripts ---------------------------------------------------------

// A session id resolves to <config>/projects/<project>/<id>.jsonl (the config folder is
// $CLAUDE_CONFIG_DIR, or ~/.claude); the subagents of a
// transcript are the JSONL files in <transcript without .jsonl>/subagents.
function sessionTranscripts(id) {
  const session = id === 'current' ? process.env.CLAUDE_CODE_SESSION_ID : id
  if (!session) throw new Error('--session current needs $CLAUDE_CODE_SESSION_ID')
  if (!/^[\w-]+$/.test(session)) throw new Error(`not a session id: ${session}`)
  const root = join(process.env.CLAUDE_CONFIG_DIR || join(homedir(), '.claude'), 'projects')
  let projects = []
  try { projects = readdirSync(root) } catch {}
  const found = projects.map(p => join(root, p, `${session}.jsonl`)).filter(f => existsSync(f))
  if (!found.length) throw new Error(`no transcript for session ${session} under ${root}`)
  return found
}

function withSubagents(file) {
  const dir = join(dirname(file), basename(file, '.jsonl'), 'subagents')
  let subs = []
  try { subs = readdirSync(dir).filter(f => f.endsWith('.jsonl')).sort().map(f => join(dir, f)) } catch {}
  return [file, ...subs]
}

function resultText(content) {
  if (typeof content === 'string') return content
  if (Array.isArray(content)) return content.map(c => (typeof c === 'string' ? c : c?.text ?? '')).join('\n')
  return ''
}

const CHUNK_BYTES = 1_048_576
const NEWLINE = 0x0a

// The lines of a file of any size, read in chunks, because one text cannot hold a file of half a gigabyte. A line ends
// only at the byte of a newline, which stands in no longer UTF-8 character; node:readline also ends one at U+2028 and
// U+2029, which JSON allows inside a text. A line with more bytes than a text can have characters is null, and its
// bytes are not kept.
function* linesOf(file) {
  const descriptor = openSync(file, 'r')
  try {
    const chunk = Buffer.allocUnsafe(CHUNK_BYTES)
    let kept = [] // the parts of a line that began in an earlier chunk
    let length = 0
    const line = end => {
      const whole = length + end.length > constants.MAX_STRING_LENGTH ? null : kept.length ? Buffer.concat([...kept, end]).toString() : end.toString()
      kept = []
      length = 0
      return whole
    }
    for (let size; (size = readSync(descriptor, chunk)) > 0;) {
      const bytes = chunk.subarray(0, size)
      let start = 0
      for (let end; (end = bytes.indexOf(NEWLINE, start)) !== -1; start = end + 1) yield line(bytes.subarray(start, end))
      length += size - start
      if (length > constants.MAX_STRING_LENGTH) kept = []
      else if (start < size) kept.push(Buffer.from(bytes.subarray(start)))
    }
    if (length) yield line(Buffer.alloc(0))
  } finally { closeSync(descriptor) }
}

// Whether the output of a call is kept. Only that of a mktemp or docker command is ever read, and all outputs together
// can be larger than the memory. The signs that quote a part of a word do not hide the name of the command; behind a
// name that a variable completes, the call is no record.
const keepsOutput = (kind, input) => kind === 'shell' && /mktemp|docker/.test(input.replace(/[\\\n'"]/g, ''))

const SKEW_MS = 1000

// Every tool call of a transcript as { file, kind, input, written, result, error, time, end, cwd }:
// kind is write (the Write tool, written is its path), code (a REPL script) or shell (a command),
// result is the text the call printed, or null when it is not kept, time is when the call was made and end when its result
// came. Claude Code also writes each shell command a REPL script runs as a shell call of its own,
// with its output in toolUseResult.stdout, so a script's commands are read there. A line that is too long to read is
// named on stderr: its calls are no record.
function toolCalls(file) {
  const calls = new Map()
  // A REPL script's shell rows are written after their command ran, so such a command ran after
  // the latest script call before its row, and before the row itself.
  let scriptStart = NaN
  let number = 0
  for (const line of linesOf(file)) {
    number++
    if (line === null) {
      process.stderr.write(`${file}:${number} is longer than ${constants.MAX_STRING_LENGTH} bytes and was not read: what its calls created has own=no\n`)
      scriptStart = NaN // it can hold a later script call
      continue
    }
    if (!line.trim()) continue
    let row
    try { row = JSON.parse(line) } catch { continue }
    const content = row?.message?.content
    if (!Array.isArray(content)) continue
    const time = Date.parse(row.timestamp ?? '')
    for (const block of content) {
      if (block?.type === 'tool_use') {
        // The same call can be written again later without a timestamp; the first row counts.
        if (calls.has(block.id)) continue
        const i = block.input && typeof block.input === 'object' ? block.input : {}
        const text = v => (typeof v === 'string' ? v : '')
        const kind = block.name === 'Write' ? 'write' : text(i.code) ? 'code' : 'shell'
        if (kind === 'code' && Number.isFinite(time)) scriptStart = time
        const virtual = row.isVirtual === true
        const input = kind === 'write' ? `write(${text(i.file_path)})` : text(i.code) || text(i.command) || text(i.cmd)
        calls.set(block.id, { file, kind, input, written: kind === 'write' ? text(i.file_path) || null : null, result: keepsOutput(kind, input) ? '' : null, done: false, error: false, time: virtual && Number.isFinite(scriptStart) ? Math.min(scriptStart, time) : time, end: time, cwd: typeof row.cwd === 'string' ? row.cwd : null })
      } else if (block?.type === 'tool_result') {
        const c = calls.get(block.tool_use_id)
        if (!c) continue
        const stdout = typeof row.toolUseResult?.stdout === 'string' ? row.toolUseResult.stdout : ''
        if (c.result !== null) c.result += resultText(block.content) + (stdout ? '\n' + stdout : '')
        c.done = true
        if (block.is_error === true) c.error = true
        if (Number.isFinite(time)) c.end = Math.max(c.end, time)
      }
    }
  }
  return [...calls.values()]
}

// The tokens of shell text: a quoted text, a comment, the start of a here-document, an operator or a word
// is one token, every other character is one of its own. Inside double quotes only a few of them count.
const TOKEN = new RegExp([
  /(?<quoted>\\[\s\S]|\$'(?:\\[\s\S]|[^\\'])*'|'[^']*')/, /(?<comment>(?<![^\s;&|()`])#[^\n]*)/,
  /<<<|<<(?<tabs>-?)[ \t]*(?<document>(?:\\[^]|'[^']*'|"[^"]*"|[^\s;&|<>()'"\\])*)/, /&&|\|\||>&|&>(?!>)/,
  /\$\{[^}"'`\\]*\}|\$\(|\(\s*\)/, /[^\s;&|()<>"'`\\$#{}!][^\s;&|()<>"'`\\${}]*/, /[\s\S]/,
].map(r => r.source).join('|'), 'y')
const QUOTED_TOKEN = /\\[\s\S]|\$\(|[^"\\$`]+|[\s\S]/y

// Stands in a segment's bare text for a quoted part: a path with a $ in it is no record.
const QUOTE = '$"'

const BLOCK_END = { if: 'fi', case: 'esac', for: 'done', while: 'done', until: 'done', select: 'done', '{': '}', '(': ')' }

// An exit, a return or an exec of a program, also right behind the bracket of a $( ) or ` `: what follows
// it in its shell does not run.
const ENDS_SHELL = /(?:^|[("{])\s*(?:(?:exit|return)\b|exec(?:\s+\d*[<>&]+(?![<>&])\s*\S+)*\s+(?!\d*[<>])\S)/
// One with a status from 1 to 99 fails the call, and a call that failed counts for nothing, when it stands in
// the call's own shell: in no block but a condition or a loop, and in no process of its own.
const failsCall = s => /^(?:exit|return)\s+[1-9]\d?\s*$/.test(s.seg) && !s.apart && s.open.every(b => !b.apart && (!b.end || ['fi', 'esac', 'done'].includes(b.end)))

// The word of a here-document that every shell reads the same way: a plain one, also behind a backslash, or one that
// stands in one pair of quotes and holds nothing that is more than text there.
const DOCUMENT_WORD = /^(?:\\?[\w.-]+|'[^'\\\n]*'|"[^"\\$`\n]*")$/

// The commands (segments) of a call's shell text, read once from left to right. Comments, the bodies of
// here-documents, the backslash and newline that join two lines, and the words that open, divide or close a
// block are left out. Behind a << with any other word than a DOCUMENT_WORD, behind one that can stand in a
// calculation, and behind a here-document without an end nothing is known, and a segment << stands for the
// rest. Each segment has seg, its text; start and end, where it stands in the call; bare, seg without its
// quoted text; open, the blocks and quotes it stands in; apart, whether a pipe or an & runs it in a process
// of its own; and sure, whether it ran when the call succeeded: not after a ||, which runs only when its left
// side failed, not after a segment that ends its shell, not after a !, not inside a condition, a loop or a
// function body, and after a && only when a skip would have failed the call. behind is the block that ended
// right before the text of a segment, which then holds its redirections, and isOpen marks a block without an end.
function segments(input) {
  const segs = []
  const open = [{ list: 0 }] // list: the index of the first segment of the current list of && and ||
  const documents = []
  let start = 0
  let at = 0
  let seg = null
  let op = { token: '' }
  let skipped = false
  let negated = false
  let closed = null // the block that ended right before
  let body = false // whether the next { or ( opens a function body
  const top = () => open.at(-1)
  const maybe = () => skipped || negated || Boolean(top().maybe)
  const add = (text, bare = text) => {
    if (!seg) segs.push(seg = { seg: '', bare: '', start, open: [...open], op, apart: op.token === '|', chained: top().chained, maybe: maybe(), behind: closed })
    seg.seg += text
    if (text.trim()) seg.end = at
    if (top().end !== '"') seg.bare += bare
  }
  const enter = (end, block = {}) => open.push({ end, at, first: segs.length, substitution: block.substitution, apart: op.token === '|', maybe: block.maybe || maybe() || top().chained, list: segs.length })
  const separate = token => {
    // Right after a && or a |, a newline only continues the line.
    if (token === '\n' && !seg && ['&&', '|'].includes(op.token)) return
    if (token === '|' && seg) seg.apart = true
    if (token === '|' && closed) for (const s of segs.slice(closed.first)) s.apart = closed.apart = true
    closed = null
    if (token === '&') for (const s of segs.slice(top().list)) { s.apart = true; s.maybe ||= s.chained; if (s.open[open.length]) s.open[open.length].apart = true }
    if (token === '||' || (seg && ENDS_SHELL.test(seg.bare) && !failsCall(seg))) skipped = true
    // A pipe or an & behind a block puts an exit in that block in a process of its own.
    if (['|', '&'].includes(token) && segs.slice(top().list).some(s => ENDS_SHELL.test(s.bare))) skipped = true
    if (token !== '|') top().chained = token === '&&'
    if ([';', '\n', '&'].includes(token)) top().list = segs.length
    seg = null
    negated = false
    op = { token, depth: open.length }
  }
  // Whether the text before an offset can have opened a calculation: a (( that is still open, or a $[ anywhere.
  const bracket = input.search(/\$(?:\\\n)*\[/)
  const inCalculation = offset => (bracket !== -1 && bracket < offset) || open.some((block, index) => block.end === ')' && open[index - 1].end === ')' && /^(?:\\\n)*\($/.test(input.slice(open[index - 1].at, block.at)))
  const unreadRest = () => {
    for (const s of segs.slice(top().list)) s.maybe = true
    seg = null
    op = { token: '\n' }
    add('<<')
    for (const block of open.slice(1)) block.isOpen = true
    return judged(segs)
  }
  while (at < input.length) {
    const inQuote = top().end === '"'
    const tokens = inQuote ? QUOTED_TOKEN : TOKEN
    tokens.lastIndex = at
    const { 0: token, groups = {} } = tokens.exec(input)
    start = at
    at = tokens.lastIndex
    if (token === '\\\n' || groups.comment) continue
    if (token === '"' || token === '`') {
      const closes = top().end === token
      if (closes) open.pop()
      add(token, QUOTE)
      if (!closes) enter(token, { substitution: token === '`' })
    } else if (token === '$(') { add(token); enter(')', { substitution: true }) }
    else if (inQuote) add(token)
    else if (groups.quoted) add(token, QUOTE)
    else if (token === "'") enter(token, { substitution: true })
    else if (groups.document !== undefined) {
      if (!DOCUMENT_WORD.test(groups.document) || inCalculation(start)) return unreadRest()
      documents.push(groups)
      if (seg) seg.end = at
    }
    else if (token === '\n') {
      for (const d of documents.splice(0)) {
        at = documentEnd(input, at, d)
        if (at === -1) return unreadRest()
      }
      separate(token)
    } else if ([';', '&', '&&', '||', '|'].includes(token)) separate(token)
    else if (token === 'function' || /^\(\s*\)$/.test(token)) { add(token); body = true }
    else if (/^[{(]$/.test(token) && (body || !seg)) {
      seg = null
      enter(BLOCK_END[token], { maybe: body })
      body = false
    } else if (token === '(') { add(token); enter(')', { substitution: true, maybe: true }) }
    else if (token === ')' && top().substitution) { open.pop(); add(token) }
    else if (token === ')' && top().end === 'esac') seg = null // the end of a pattern
    else if (token === top().end && (token === ')' || !seg)) {
      closed = open.pop()
      seg = null
      op = { token: '' }
    } else if (/^(?:if|case|for|while|until|select)$/.test(token)) {
      if (/^(?:for|select)$/.test(token)) add(token) // the list behind it is read once, before the loop
      enter(BLOCK_END[token], { maybe: true })
    } else if (token === '!' && !seg) negated = true
    else if (seg || !/^(?:\s|then$|do$|else$|elif$)/.test(token)) add(token)
  }
  // A shell reports an error for a call that ends in a quote or a bracket. When it succeeded, it was read wrongly here.
  if (open.some(b => b.end === '"' || b.substitution)) for (const s of segs) s.maybe = true
  for (const block of open.slice(1)) block.isOpen = true
  return judged(segs)
}

// Where the last line of a here-document's body ends, or -1 when it has none. When no part of the
// document's word is quoted, a backslash joins two lines of the body too.
function documentEnd(input, at, { tabs, document }) {
  const word = document.replace(/\\(.)|['"]/g, '$1')
  const joined = word === document ? '(?<!(?<!\\\\)(?:\\\\\\\\)*\\\\\\n)' : ''
  const end = new RegExp(`(?<=\\n)${joined}${tabs ? '\\t*' : ''}${escape(word)}(?=\\n|$)`, 'g')
  end.lastIndex = at
  return end.test(input) ? end.lastIndex : -1
}

// Says of each segment whether it surely ran. One after a && did only when nothing hides that its left
// side failed: a later command that no && joins, a pipe behind its block, or the command around its $( ).
function judged(segs) {
  const shows = (s, { op }) => ['', '&&'].includes(op.token) || (op.token === '|' && op.depth >= s.open.length)
  segs.forEach((s, i) => { s.sure = !s.maybe && (!s.chained || (!substituted(s) && segs.slice(i + 1).every(later => shows(s, later)))) })
  return segs
}

// Whether a segment stands inside $( ) or ` `.
const substituted = s => s.open.some(b => b.substitution)

// The segments of a call, read once.
const parsed = c => (c.segments ??= segments(c.input))

// The segments of a call that surely ran, located once, because every entry of the listing is looked for in them.
const located = c => (c.located ??= [...locate(c)])

// Whether a segment is a command of the call itself: in no block and no process of its own.
const atTopLevel = s => !s.apart && s.open.length === 1

const escape = s => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
const snippet = s => s.replace(/\s+/g, ' ').trim().slice(0, 160)
// The words of a shell segment, with quotes removed; a word can join quoted and bare parts ('/a b'/x). A
// quote is open at the end of a segment when a $( ) in it holds more than one command.
const words = seg => (seg.match(/(?:\\[\s\S]|'[^']*'|"(?:\\[\s\S]|[^"\\])*"?|[^\s'"\\])+/g) ?? []).map(w => w.replace(/'([^']*)'|"([^"]*)"/g, (_, a, b) => a ?? b))
const norm = path => join(real(dirname(path)), basename(path))
// The folders that a path names one after the other, as lstat() gives them, or null in the place of one that is gone or
// cannot be read. Behind a link stand the folders that the link names, because one of them can be a link or new too.
const foldersOf = path => path.split('/').flatMap((_, index, parts) => {
  const folder = parts.slice(0, index + 1).join('/') || '/'
  try {
    const stat = lstatSync(folder)
    if (!stat.isSymbolicLink()) return [stat]
    realpathSync.native(folder) // an error for a link that leads nowhere or in a circle
    const target = readlinkSync(folder)
    // The links before this one are read already. Read again behind each link, they would double the work every time.
    return [stat, ...foldersOf(target.startsWith('/') ? target : `${real(dirname(folder))}/${target}`)]
  } catch { return [null] }
})
// Whether a path names the same folder as when the call used it: the one question for the folder of a cd, of a path and of
// a branch. Every folder and link of the path has to be older than the call, because a newer one can stand in the place of
// an old one, or have been missing. The /. asks whether the last one is a folder that a cd can enter.
const isUnchanged = (path, { time }) => foldersOf(`${path}/.`).every(stat => stat?.birthtimeMs < time)
// A path with a variable, the output of a command, a backslash or a { in it is unknown, and so is one with a < or a >,
// where a redirection begins right behind the word. One that begins with a ~ is unknown because valueOf() has already
// replaced each ~ that a shell expands, and one with a = because zsh looks for a program of that name. A .. stays in
// the path, for real().
const absolute = (p, dir) => (typeof p !== 'string' || !p || /^[~=]|[$`\\{<>]/.test(p) ? null : p.startsWith('/') ? p : dir ? `${dir}/${p}` : null)

// The first of some words that is a command, after variable assignments and prefixes such as sudo or env, and the
// words behind it. A word later in the segment (echo mkdir x) is no command.
function withoutPrefixes(list) {
  let first = 0
  while (first < list.length && (/^\w+=(?!.*(?:\$\(|`))/.test(list[first]) || ['sudo', 'env', 'command', 'time', 'nohup', 'exec'].includes(list[first]))) first++
  return { name: list[first] ?? '', args: list.slice(first + 1) }
}

// 'A=1' is the name of a program, because a shell sees an assignment only in a name without quotes.
const PROGRAM_LIKE_ASSIGNMENT = /^\s*(?:\w+=\S*\s+)*[^\s=]*['"\\][^\s=]*=/

// The command that a segment runs, as far as it is seen without the certain text: its name, its args, and written, the
// paths that it redirects an output to. A segment that only stores an output, name=$(command), runs that command, and
// storedIn is the name. A $( ), a ` ` or a variable can hide where a word ends, and an option or several words can stand
// in the place of a variable or a pattern: isUnread says that nothing is known of the paths among the args.
function command({ seg, bare }) {
  const text = seg.trim()
  const [, storedIn = null, , inner] = /^(\w+)=("?)\$\(([^()]*)\)\2$/.exec(text) ?? []
  const { name, args } = withoutPrefixes(words(inner ?? text))
  const written = [...bare.matchAll(/(?<![=>-])>>?\s*([^\s&|;<>()]+)/g)].map(([, path]) => path).filter(path => !/[*?[]/.test(path))
  return { name, args: args.filter(word => !/^\d?>/.test(word)), storedIn, written, isUnread: /[$`*?[]|\\$|&>/.test(seg) || PROGRAM_LIKE_ASSIGNMENT.test(seg) }
}

// The options of each command that change nothing about which paths it makes: the letters, other names, and the
// options whose next word is their value. A value can also stand right behind the letter of -m and -p. With any other
// option the paths of the command are unknown.
const OPTIONS = Object.fromEntries(Object.entries({
  mkdir: ['pv', '--parents --verbose -m\\d+', '-m --mode'], touch: ['am', '', '-t -d -r --date --reference'],
  cp: ['HLPRacdflprsvx', '--recursive --archive --force --verbose', '-S --suffix -t'], mv: ['fv', '--force --verbose', '-S --suffix -t'],
  ln: ['FLPfhnsv', '--symbolic --force --no-dereference --verbose', '-S --suffix -t'], install: ['Ccpv', '--preserve-timestamps --verbose', '-m -o -g --mode --owner --group -t'],
  mktemp: ['dq', '--directory --quiet -p.+', '-p'], unzip: ['CLXajoq', '', '-d'], wget: ['Ncq', '-nv --quiet --no-verbose --no-check-certificate', '-O -T -t -U --timeout --tries'],
  curl: ['#LNSfgikLsv', '--silent --show-error --fail --fail-with-body --location --compressed --insecure --globoff --progress-bar', '-o --output -A -F -H -X -b -d -e -m -u -w --user-agent --header --request --data --data-binary --max-time --connect-timeout --retry --retry-delay --user --write-out --url'],
  git: ['P', '--no-pager --no-optional-locks', '-C -c'],
  'git clone': ['lnqsv', '--local --no-checkout --quiet --verbose --progress --shared --no-hardlinks --no-tags --single-branch --no-single-branch --recurse-submodules --recursive', '-b -c -j -o -u --branch --config --depth --filter --jobs --origin --reference --template --upload-pack'],
  'git worktree add': ['dfq', '--detach --force --quiet --checkout --no-checkout --lock --track --no-track --guess-remote --no-guess-remote --orphan', '-b -B --reason'],
  'git switch': ['fqt', '--force --quiet --track --no-track --discard-changes', '-c -C --create --force-create'],
  'git checkout': ['fqt', '--force --quiet --track --no-track', '-b -B'], 'git branch': ['fqt', '--force --quiet --track --no-track', ''],
}).map(([name, [letters, names, values]]) => [name, { flag: new RegExp(`^(?:-[${letters}]+|${names.split(' ').join('|') || '(?!)'})$`), values: values.split(' ') }]))
// They take an option behind an operand as one of their options on every system.
const isOrdered = name => /^(?:cp|install|ln|mkdir|mktemp|mv|touch)$/.test(name)

// The options with a value, as [option, value], and the operands of a command, or null when an option is not in OPTIONS.
function readArguments(name, args) {
  const { flag, values } = OPTIONS[name] ?? {}
  const options = []
  const operands = []
  for (let index = 0; index < args.length; index++) {
    const argument = args[index]
    const [, long, value] = /^(--[\w-]+)=(.*)$/s.exec(argument) ?? []
    if (!argument.startsWith('-')) {
      if (name === 'git') return { options, operands: args.slice(index) }
      operands.push(argument)
    } else if (!flag || (operands.length && isOrdered(name))) return null
    else if (argument === '--' && !/^(?:git|unzip)$/.test(name)) return { options, operands: [...operands, ...args.slice(index + 1)] }
    else if (values.includes(argument) && index + 1 < args.length) options.push([argument, args[++index]])
    else if (values.includes(long) && name !== 'curl') options.push([long, value]) // curl reads the value only from the next word
    else if (!flag.test(argument)) return null
  }
  return { options, operands }
}

// The verb of a git command, the folder that its -C names, and its options and operands, or null when they are unknown.
function readGit(args, folder) {
  const { options, operands: [first = '', ...rest] } = readArguments('git', args) ?? { options: [], operands: [] }
  const named = options.filter(([option]) => option === '-C').map(([, path]) => absolute(path, folder))
  const verb = first === 'worktree' ? `${first} ${rest.shift()}` : first
  const read = named.length > 1 || /\s/.test(first) ? null : readArguments(`git ${verb}`, rest)
  return read && { verb, folder: named.length ? named[0] : folder, ...read }
}

// The paths a segment creates: the targets of mkdir and touch, the destination of cp, mv, ln and install (and the copy
// under it when it is a folder), the folder of git clone and git worktree add, the output of curl, wget and unzip, and
// a > or >> redirection outside quotes. Sources, read paths and deleted paths are not among them.
// A path that ends in a / or a . names no file.
const NAMELESS = /(?:^|\/)\.{0,2}$/
function destinations({ command: { name, args, written, isUnread }, folder }) {
  const file = path => (NAMELESS.test(path) ? null : absolute(path, folder))
  const found = written.map(file)
  const git = !isUnread && name === 'git' ? readGit(args, folder) : null
  const { options, operands } = git ?? (isUnread || name === 'git' ? null : readArguments(name, args)) ?? { options: [], operands: [] }
  const value = (...names) => { // programs do not agree on which of two counts
    const found = options.filter(([option]) => names.includes(option))
    return found.length === 1 ? found[0][1] : undefined
  }
  // cp on macOS copies only what is in a source with a / at its end, and a . or .. is no name.
  const under = target => (target ? operands : []).filter(path => !NAMELESS.test(path)).map(path => `${target}/${basename(path)}`)
  if (git?.verb === 'worktree add') found.push(absolute(operands[0], git.folder))
  else if (git?.verb === 'clone') {
    // Without a second operand the folder has the name of the source. That counts only where the call's folder is known.
    const [source = '', target = folder && /(?:^|\/)(?!\.{0,2}(?:\.git)?\/*$)([\w.-]+?)(?:\.git)?\/*$/.exec(source)?.[1]] = operands
    // A .bundle goes from the name too, and a local file with a .git at its end can be a bundle, which keeps the .git.
    const isNamed = operands.length === 2 || (!/\.bundle$/.test(target) && (!/\.git\/*$/.test(source) || /^[^/]+:/.test(source)))
    if (operands.length < 3 && isNamed) found.push(absolute(target, git.folder))
  } else if (['curl', 'wget', 'unzip'].includes(name)) {
    const target = { curl: value('-o', '--output'), wget: value('-O'), unzip: value('-d') }[name]
    // A - is the standard output, and curl puts a part of the URL in the place of a #1.
    found.push(name === 'unzip' ? absolute(target, folder) : target === '-' || (name === 'curl' && /#/.test(target)) ? null : file(target))
  } else if (name === 'touch') found.push(...operands.filter((path, index) => path !== '-' && (index || !/^(?:\d{8}|\d{10})$/.test(path))).map(file)) // the first can be a date
  else if (name === 'mkdir') found.push(...operands.map(path => absolute(path, folder)))
  else if (['cp', 'mv', 'ln', 'install'].includes(name)) {
    if (value('-t') !== undefined) found.push(...under(value('-t')).map(path => absolute(path, folder)))
    else if (operands.length >= 2) {
      const target = operands.pop()
      found.push(...[target, ...under(target)].map(path => absolute(path, folder)))
    }
  }
  return found.filter(Boolean)
}

// --- The certain text of a call ----------------------------------------------------------
// A variable, a ~ and the folder of a cd are used only in the certain text of a call: from its start up to the first
// form that is not written down here. Written down are simple commands, one behind the other: with a ; a newline, an &&
// or a | between them. bash and zsh read them the same way, and none of them changes a variable or the folder except as
// locate() follows it. A block, a || or an & is not written down: whether a command in it or behind it ran depends on
// too much. Two more rules look at the text in another way: the certain text ends where segments() reads another
// command, and a variable that two places of the call can set, or a folder beside a cd that locate() did not follow, is
// unknown.

// The parts of a word. ${name=text} and $name[text] are none, because they can set a variable. A $( ) changes
// nothing outside, whatever command it holds, but a bracket, a comment, a << or a case in it can hide its end. Behind a
// wrong ${ } bash goes on in the next line, so ${1x}, ${#name%text} and ${name/} are none either. Neither is a $$ or
// another sign before a quote: zsh reads $$'a' as a $ and a $'a'.
const CHARACTER = String.raw`[\w./:@%+,=^~*?\[\]{}!-]|\\[^\n]|(?<=[\w./-])#`
const NAME = String.raw`(?:\d+|[A-Za-z_]\w*(?:\[\d+\])?)`
const variable = behindSign => String.raw`\$(?:[?#$!@*]${behindSign}|\w+(?!\w)|\{(?:[?#!@*]|#?${NAME}|${NAME}(?:(?:%%?|##?|:?-)[\w./:@%+,*?-]*|/[\w./:@%+,*?-]+))\})(?!\[)`
const VARIABLE = variable(`(?!['"])`)
const SINGLE = `'[^']*'`
const BACKTICK = '`[^`\\\\#()<\'"]*`'
const quoted = inner => String.raw`[^"\\$${'`'}]|\\[^\n]|\$(?=[\s"|)])|${variable('')}|${inner}`
const substitution = inner => String.raw`\$\((?!case\b)(?:${CHARACTER}|(?:[\s;|&>]|<(?!<))(?!case\b)|${SINGLE}|"(?:${quoted(inner)})*"|${VARIABLE}|${inner})*\)`
const SUBSTITUTION = substitution(substitution('(?!)'))
const DOUBLE = `"(?:${quoted(SUBSTITUTION)})*"`
const WORD = String.raw`(?![{}](?:[\s;|&)]|$))(?:${[CHARACTER, SINGLE, DOUBLE, VARIABLE, SUBSTITUTION, BACKTICK].join('|')})+`

// What stands around the words. A backslash and newline is a blank only behind a blank. A redirection names 1, 2 or no
// number: another one can stand for nothing that is open, and zsh reads one with two digits as a word. A <1-5> is a
// pattern for a number in zsh.
const BLANK = String.raw`(?:[ \t]|(?<=(?<!\\)[ \t])\\\n)`
const REDIRECTION = String.raw`(?<!\})(?:(?:2>&1|1?>&2)(?![^\s;|&)])|(?:[12]?>>?|&>|<(?!\d*-\d*>))(?!!)[ \t]*${WORD})`
const DOCUMENT = String.raw`(?<!\})<<-?[ \t]*(?:\w+|'\w+'|"\w+")(?![^\s;|&)<>])`
const FORMS = Object.fromEntries(Object.entries({
  blanks: String.raw`${BLANK}*(?:(?<=^|[ \t]\\\n|(?<!\\)[\s;|&(])#[^\n]*)?`,
  command: String.raw`(?!\d*[<>])${WORD}(?:${BLANK}*(?:${REDIRECTION}|${DOCUMENT})|${BLANK}+(?!\d+[<>])${WORD})*`,
  separator: String.raw`&&|;(?![;&|])|\n|\|(?![&|])`,
}).map(([name, form]) => [name, new RegExp(form, 'y')]))
const PARTS = new RegExp(`(?<redirection>${REDIRECTION})|(?<document>${DOCUMENT})|${WORD}`, 'g')
const DOCUMENT_TEXT = new RegExp(`^(?:"|${quoted(SUBSTITUTION)})*$`)

const oneOf = (flags, ...lists) => new RegExp(`^(?:${lists.map(list => list.source).join('|')})$`, flags)

// Every builtin and reserved word of bash 3.2, bash 5.3 and zsh 5.9, also those of the modules that zsh can load, from
// the lists that the shells print and from their manuals. Such a word is known only as HARMLESS says. Every other name
// is a program, which cannot change the shell: a function or an alias of that name needs a form not written down here.
const SHELL_WORD = oneOf('',
  /[!.:{}[\]-]|\[\[|\]\]|alias|autoload|bg|bind|bindkey|break|builtin|bye|caller|cap|case|cd|chdir|chgrp|chmod|chown|clone|command|comp\w+|continue|coproc/,
  /declare|dirs|disable|disown|do|done|echo|echotc|echoti|elif|else|emulate|enable|end|esac|eval|example|exec|exit|export|false|fc|fg|fi|float|for|foreach/,
  /function|functions|getcap|getln|getopts|hash|help|history|if|in|integer|jobs|kill|let|limit|ln|local|log|logout|mapfile|mkdir|mv|nameref|nocorrect|noglob/,
  /pcre_\w+|popd|print|printf|private|pushd|pushln|pwd|r|read|readarray|readonly|rehash|repeat|return|rm|rmdir|sched|select|set|setcap|setopt|shift|shopt/,
  /source|stat|strftime|suspend|sync|sys\w+|test|then|time|times|trap|true|ttyctl|type|typeset|ulimit|umask|unalias|unfunction|unhash|unlimit|unset|unsetopt/,
  /until|vared|wait|whence|where|which|while|zcompile|zcurses|zdelattr|zf_\w+|zformat|zftp|zgdbmpath|zgetattr|zle|zlistattr|zmodload|zparseopts|zprof|zpty/,
  /zregexparse|zselect|zsetattr|zsocket|zstat|zstyle|zsystem|ztcp|ztie|zuntie/,
)

// The commands of that list, with their words, that change no variable, no folder and not how the text behind them is
// read, and do not end the shell. Those from chgrp to sync are programs as long as no zmodload loads the module with a
// builtin of that name.
const OPERAND = String.raw`(?:[\w./:@%+,-]|\$[?#]|${SINGLE}|${DOUBLE})+`
const HARMLESS = oneOf('s',
  /(?::|echo|false|pwd|true|chgrp|chmod|chown|ln|mkdir|mv|rm|rmdir|stat|sync)(?: .*)?|umask(?: \d+)?/,
  new RegExp(String.raw`(?:test|\[) (?:! )?(?:-[a-suw-zA-QS-Z] ${OPERAND}|${OPERAND}(?: (?:[!=]?=|-[a-z]{2}) ${OPERAND})?)(?: \])?`),
  /printf (?:'(?!-)(?:[^%'\\]|\\[^%]|%%|%[-\d.]*[bs])*'|"(?!-)(?:[^%"\\$`]|\\[^%]|%%|%[-\d.]*[bs])*")(?: .*)?/,
  /wait(?: (?:\d+|\$!))*|kill(?: -\w+)?(?: (?:\d+|\$!))+|set(?: [-+](?:[eux]+|[eux]*o pipefail))+|(?:type|whence|where|which)(?: [\w./+-]+)+/,
)

// The variables that a shell sets or changes by itself, or reads to split or find something: the names in the manuals
// of bash 5.3 and zsh 5.9 and in the lists of both shells, in any letter case, because zsh ties path to PATH. An
// assignment does not tell their value, and it can change how the text behind it is read. COMMAND_MODE, WGETRC and the
// names that begin with CURL, DYLD, GIT, LD, UNZIP, XDG or ZIPINFO change where a program of OPTIONS writes, or whether.
const SHELL_VARIABLE = oneOf('i',
  /\d\w*|_|\w+_PID|(?:BASH|COMP|DIRSTACK|EPOCH|HIST|HOST|PROMPT|READLINE|TRY_BLOCK|ZLE|ZSH|dis_|zcurses)\w*|ARGC|ARGV0|argv|BAUD|CDPATH|COLUMNS|COPROC/,
  /CPUTYPE|COMMAND_MODE|(?:CURL|DYLD|GIT|LD|XDG)_\w+|(?:UNZIP|ZIPINFO)(?:OPT)?|(?:SYSTEM_)?WGETRC|EGID|ERRNOS?|EUID|FIGNORE|FPATH|FUNCNAME|FUNCNEST|GID|GLOBSORT|GROUPS|HOME|IFS|KEYBOARD_HACK|KEYTIMEOUT|LINENO|LINES|LISTMAX|LOGCHECK/,
  /LOGNAME|MACHTYPE|MAILCHECK|MAILPATH|MANPATH|MAPFILE|MATCH|MBEGIN|MEND|MODULE_PATH|NULLCMD|OLDPWD|OPTARG|OPTERR|OPTIND|OSTYPE|PATH|PIPESTATUS/,
  /POSIXLY_CORRECT|PPID|PS\d|PSVAR|PWD|RANDOM|READNULLCMD|REPLY|REPORTMEMORY|REPORTTIME|RPROMPT\d*|RPS\d|SAVEHIST|SECONDS|SHELL|SHELLOPTS|SHLVL|SPROMPT|SRANDOM|TERM|TIMEFMT|TMOUT/,
  /TMPPREFIX|TTY|TTYIDLE|UID|USERNAME|VENDOR|WATCH|WATCHFMT|WORDCHARS|ZPCRE_OP|aliases|builtins|commands|funcfiletrace|funcsourcetrace|funcstack/,
  /functions|functions_source|functrace|galiases|jobdirs|jobstates|jobtexts|keymaps|langinfo|modules|nameddirs|options|parameters|patchars/,
  /reswords|saliases|signals|status|sysparams|termcap|terminfo|userdirs|usergroups|widgets/,
)

// The longest call with a certain text. The longest of 97,000 recorded calls has 71,000 characters, and with 8,000,000
// the expressions here need more memory than the engine gives them, which ends the script with an error.
const CERTAIN_TEXT_LIMIT = 100_000

// Whether a word assigns a variable, and whether it names one that the script can follow.
const isAssignment = word => /^\w+=/.test(word)
const assignedText = word => word.slice(word.indexOf('=') + 1)
const isFree = word => /^\w+(?:=|$)/.test(word) && !SHELL_VARIABLE.test(word.split('=')[0])

// A redirection that cannot fail. Behind another one the command may not have run. certainText() leaves only the << of a
// here-document whose text is plain; in another one an unset variable is an error behind a set -u.
const isSafe = redirection => /^(?:<<|2>&1|1?>&2|(?:[12]?>>?|&>|<)[ \t]*\/dev\/null)$/.test(redirection)

// Whether a command is known: a program with a plain name or in a folder that a variable names, a SHELL_WORD that
// HARMLESS holds with its words, or what locate() follows: a cd, or an assignment or an export that sets no
// SHELL_VARIABLE. An assignment before a program holds only for that program.
function isKnown({ words, redirections }) {
  const first = words.findIndex(word => !isAssignment(word))
  const [name, ...rest] = words.slice(first)
  if (first === -1) return words.length === 1 && !redirections.length && isFree(words[0])
  if (first === 0) {
    if (name === 'cd') return redirections.every(isSafe)
    if (name === 'export') return !redirections.length && rest.every(isFree)
    if (/^(?:\$\w+|\$\{\w+\}|"\$\w+|"\$\{\w+\})\/[\w./+-]*"?$/.test(name)) return true
  }
  return (/^[\w./:][\w./+-]*$/.test(name) && !SHELL_WORD.test(name)) || HARMLESS.test([name, ...rest].join(' '))
}

// The certain text of a call: its commands with their words and redirections; end, where it ends, always behind a whole
// command; and outside, the call with blanks in the place of its here-documents.
function certainText(input) {
  const commands = []
  const documents = []
  let at = 0
  let end = 0
  let outside = input
  const next = form => {
    FORMS[form].lastIndex = at
    const [found = ''] = FORMS[form].exec(input) ?? []
    at += found.length
    return found
  }
  reading: while (input.length <= CERTAIN_TEXT_LIMIT) {
    next('blanks')
    const start = at
    const text = next('command')
    const parts = [...text.matchAll(PARTS)]
    const command = {
      text, start, end: at, redirections: parts.map(({ groups }) => groups.redirection ?? groups.document).filter(Boolean),
      words: parts.filter(({ groups }) => !groups.redirection && !groups.document).map(([word]) => word),
    }
    documents.push(...parts.map(({ groups }) => groups.document).filter(Boolean).map(document => ({ document, redirections: command.redirections })))
    if ((text && !isKnown(command)) || (documents.length && text.includes('\n'))) break
    if (text) commands.push(command)
    next('blanks')
    const separator = next('separator')
    if (!text && separator && separator !== '\n') break // zsh reads on behind an && and a ;, and bash does not
    if (!separator && (at < input.length || documents.length)) break
    for (const { document, redirections } of separator === '\n' ? documents.splice(0) : []) {
      const [, tabs, quote, word] = /<<(-?)\s*(['"]?)(\w+)/.exec(document)
      const last = new RegExp(`^${tabs && '\\t*'}${word}(?:\\n|$(?![^]))`, 'gm')
      last.lastIndex = at
      const found = last.exec(input)
      const body = input.slice(at, found?.index)
      if (!found || !(quote || DOCUMENT_TEXT.test(body))) break reading
      if (quote || !/[$`]/.test(body)) redirections[redirections.indexOf(document)] = '<<'
      outside = outside.slice(0, at) + ' '.repeat(last.lastIndex - at) + input.slice(last.lastIndex)
      at = last.lastIndex
    }
    if (!documents.length) end = at
    if (!separator) break
  }
  return { commands: commands.filter(command => command.end <= end), end, outside }
}

// A value that every shell reads as itself, also without quotes around it, and one that they read so between double quotes.
const PLAIN = /^[\w./,:@%+-]*$/
const PLAIN_IN_QUOTES = /^[\w./,:@%+ -]*$/

// The text that both shells make of a word of the certain text, or null when it is unknown. A $name before a : or a
// letter outside ASCII is unknown, because zsh reads more than the name there, and so is a pattern, a brace, and a ~ or
// = that a shell can replace. Only a ~ at the start of a word or of an assigned value is the home folder.
const KNOWN_VARIABLE = String.raw`\$(?:(?<name>\w+)(?![\w[:\u0080-\uffff])|\{(?<braced>\w+)\})`
const OPEN_PIECE = new RegExp([String.raw`(?<text>(?!^=)[\w./:@%+,#=-]+)`, String.raw`\\(?<escaped>[^])`, `'(?<single>[^']*)'`, `"(?<double>(?:${quoted(SUBSTITUTION)})*)"`, KNOWN_VARIABLE, String.raw`(?<home>^~(?=/|$))`, `(?<output>${[VARIABLE, SUBSTITUTION, BACKTICK].join('|')})`, String.raw`(?<pattern>[*?[])`, '[^]'].join('|'), 'g')
const DOUBLE_PIECE = new RegExp([String.raw`(?<text>[^\\$${'`'}]+)`, String.raw`\\(?<escaped>[\\$"${'`'}])`, String.raw`(?<backslash>\\)`, KNOWN_VARIABLE, '[^]'].join('|'), 'g')
function valueOf(word, variables, home, pieces = OPEN_PIECE) {
  if (/^[\w./:@%+,-]*$/.test(word)) return word
  let value = ''
  for (const { groups } of word.matchAll(pieces)) {
    const { text, escaped, single, double, name, braced, backslash } = groups
    const piece = text ?? escaped ?? single ?? backslash ?? (double !== undefined ? valueOf(double, variables, home, DOUBLE_PIECE) : groups.home ? home : variables.get(name ?? braced))
    if (typeof piece !== 'string' || (pieces === OPEN_PIECE && (name ?? braced) && !PLAIN.test(piece))) return null
    value += piece
  }
  return value
}

// A text as it stands and as a shell reads it, with the lines joined that end in a backslash. A name or a word that
// stands over two lines shows only in the second one, and what a quote keeps apart only in the first.
const readings = text => [text, text.replaceAll('\\\n', '')]

// Whether only one place in a text can set a variable, found without reading the text: the name before an operator that
// assigns or counts, behind one that counts, behind a for or a select, or at the end of an option such as -vname.
function setOnce(name, text) {
  const places = new RegExp(String.raw`(?<![\w$])${name}(?:\+\+|--|\s*[-+*/%&|^:<>]{0,2}=)|(?:\+\+|--)${name}\b|\b(?:for|select)\s+${name}\b|(?<=\s-\w+)${name}\b`, 'g')
  return readings(text).every(reading => reading.match(places)?.length === 1)
}

// A command that can put another folder in the place of one, or open one that a cd could not enter.
const CHANGES_FOLDERS = /\b(?:mv|chmod|chown)\b/

// Whether a word that changes the folder stands just so often in a text, outside $( ) and ` `.
const OUTPUTS = new RegExp(`${SUBSTITUTION}|${BACKTICK}`, 'g')
const movesOnly = (times, text) => readings(text).every(reading => (reading.replace(OUTPUTS, '').match(/(?<![\w./-])(?:cd|chdir|pushd|popd)(?![\w./-])/g)?.length ?? 0) === times)

// The commands of the certain text by the segment that each begins, and the offset where the certain text ends: at the
// latest where segments() and certainText() read the call in two ways.
function agreed(segmentList, { commands, end }) {
  const found = new Map()
  let index = 0
  for (const command of commands) {
    const first = segmentList[index]
    while (segmentList[index + 1]?.start < command.end && substituted(segmentList[index + 1])) index++
    if (first?.start !== command.start || segmentList[index].end !== command.end) return { found, end: command.start }
    found.set(first, command)
    index++
  }
  return { found, end }
}

// The command that a command of the certain text runs, as command() gives it, or null when an assignment before it can be
// an error. name=$(command) runs the command in the $( ). Behind an assignment, sudo, env or nohup another program can
// stand than it seems, so there the name is null. Nothing is known of the paths among the words with an unknown word,
// with a pattern, because zsh runs no command with one that no file fits, and with a redirection that can fail.
function knownCommand({ words, redirections }, value) {
  const [, storedIn = null, , inner] = /^(\w+)=("?)\$\(([^()]*)\)\2$/s.exec(words.length === 1 ? words[0] : '') ?? []
  const stored = inner === undefined ? null : certainText(inner)
  if (stored?.commands.length === 1 && stored.commands[0].text === inner.trim()) {
    const known = knownCommand(stored.commands[0], value)
    // An error in a word ends only the $( ), and then nothing was written.
    return known && { ...known, storedIn, written: known.args.includes(null) ? [] : known.written }
  }
  const isPrefixed = isAssignment(words[0]) || ['sudo', 'env', 'nohup'].includes(words[0])
  if (words.slice(0, words.findIndex(word => !isAssignment(word))).some(word => value(assignedText(word)) === null)) return null
  const isPattern = words.some(word => /[*?[]/.test(word) && [...word.matchAll(OPEN_PIECE)].some(({ groups }) => groups.pattern))
  // Without quotes, an empty value is no word.
  const [name, ...args] = words.map(word => ({ word, text: value(word) })).filter(({ word, text }) => text !== '' || /['"]/.test(word)).map(({ text }) => text)
  const failing = redirections.findIndex(redirection => !isSafe(redirection))
  const opened = isPattern ? [] : redirections.slice(0, failing === -1 ? undefined : failing + 1)
  return {
    name: isPrefixed ? null : name, args, storedIn: null, isUnread: args.includes(null) || failing !== -1,
    written: opened.map(redirection => /^[12&]?>>?(?!&)\s*([^]+)$/.exec(redirection)?.[1]).filter(Boolean).map(value),
  }
}

// Each segment of a shell call that surely ran, with the command it runs and the folder it runs in: the transcript row's
// working folder, changed by the cd commands before it. The folder is unknown outside the certain text and after a cd
// that may not have run or may have failed. A variable is known in the same places, when only one place of the call can
// set it, and that place surely gave it a plain value, or stored the output of a mktemp segment in it. prints is that
// segment when a command prints the variable alone.
function* locate(call) {
  const certain = certainText(call.input)
  let { found, end } = agreed(parsed(call), certain)
  // Behind an && a command ran only when nothing hides that its left side failed, and text that is not read can hide it.
  const isWhole = end === call.input.length
  const variables = new Map()
  const value = word => valueOf(word, variables, homedir())
  // A word without an error has a value when each output and each variable that the call sets has one.
  const canStop = word => valueOf(assignedText(word).replace(OUTPUTS, 'x'), new Map([...variables].map(([name, text]) => [name, text === null || typeof text === 'object' ? 'x' : text])), homedir()) === null
  const isFollowed = movesOnly([...found.values()].filter(({ words }) => words[0] === 'cd').length, certain.outside.slice(0, end))
  let folder = isFollowed ? call.cwd : null
  for (const segment of parsed(call)) {
    const { text, words = [] } = found.get(segment) ?? {}
    const [first] = words
    const assigned = first === 'export' ? words.slice(1).filter(isAssignment) : words.length === 1 && isAssignment(first) ? words : []
    const values = new Map(assigned.map(word => [word.split('=', 1)[0], value(assignedText(word))])) // an export reads all of its words before it sets a variable
    // A program is unknown in an unknown folder, and an export with an error in a word ends the call with success in zsh.
    if ((/^"?\$/.test(first) && value(first) === null) || (first === 'export' && assigned.some(canStop))) end = Math.min(end, segment.start)
    const isSure = segment.start < end && found.has(segment) && segment.sure && (!segment.chained || isWhole)
    const exact = isSure ? knownCommand(found.get(segment), value) : null
    const plain = command(segment)
    // In a pipe an error in a word ends only that command. The plain reading also sees an output that a command inside a
    // $( ) of this one redirects.
    const isExact = exact && !(segment.apart && exact.args.includes(null))
    const written = isExact ? [...exact.written.map(path => absolute(path, folder)), ...plain.written.filter(path => path.startsWith('/'))] : plain.written
    const isNamed = isExact && exact.name !== null
    const placed = { ...segment, command: { ...(isNamed ? exact : plain), written }, folder: isNamed ? folder : null }
    for (const [name, text] of values) {
      if (!isSure || segment.apart) {
        variables.set(name, undefined) // it may not be set
        continue
      }
      const kept = isExact && exact.storedIn && exact.name === 'mktemp' ? placed : PLAIN_IN_QUOTES.test(text ?? '$') ? text : null
      variables.set(name, setOnce(name, certain.outside) ? kept : null)
    }
    if (first === 'cd') {
      const to = words.length === 2 && isSure && !segment.apart ? value(words[1]) : null
      const next = isFollowed && to && !/^[-+]/.test(to) ? absolute(to, folder) : null
      // A cd takes a .. out of the text, but bash looks at the folder before it too. Whether the folder without the .. is
      // unchanged is asked where a command uses it.
      folder = next && !CHANGES_FOLDERS.test(call.input) && isUnchanged(next, call) ? resolve(next) : null
    } else if (segment.sure && (plain.storedIn || !['cd', 'pushd', 'popd'].includes(plain.name))) {
      const [, , , printed, braced] = /^(?:echo|printf\s+(['"])%s\\n\1)\s+("?)\$(?:(\w+)|\{(\w+)\})\2$/.exec(text) ?? []
      yield Object.assign(placed, { prints: isSure && !segment.apart ? variables.get(printed ?? braced) : null })
    }
  }
}

// A record counts only when the object was made while the call ran: not before the call was written
// (a call row is written before its command runs), and at most a second after its result. A call that
// failed, or whose result never came, counts for nothing.
const inWindow = (c, born) => c.done && !c.error && Number.isFinite(born) && born > 0 && Number.isFinite(c.time) && born >= c.time && born <= c.end + SKEW_MS

// The templates of a mktemp command: start is the text before the Xs, and name matches the names it can
// make (the Xs become random letters and digits), but not the template itself. A mktemp with -t or --tmpdir
// has none: on macOS -t takes the word as a prefix and keeps its Xs, and --tmpdir names the folder.
function templates({ args, isUnread }) {
  const { operands } = (isUnread ? null : readArguments('mktemp', args)) ?? { operands: [] }
  return (operands.length > 1 ? [] : operands).map(operand => /^(.*?)(X{3,})$/.exec(operand)).filter(Boolean)
    .map(([, start, random]) => ({ start, name: `${escape(basename(start + 'X').slice(0, -1))}(?!${random})[A-Za-z0-9]{${random.length}}` }))
}

// Whether a path fits a template of a mktemp segment, in the template's folder.
function fitsTemplate({ command, folder }, path) {
  return templates(command).some(({ start, name }) => {
    if (!new RegExp(`^${name}$`).test(basename(path))) return false
    const parent = absolute(dirname(start + 'X'), folder)
    return !start.includes('/') || (parent !== null && norm(parent) === norm(dirname(path)))
  })
}

// The mktemp segments of a call that print their path: at the top level and not redirected, and, when
// the path is stored in a variable, with a later echo or printf of that variable alone. An exec can
// redirect the output of the whole call, so with such an exec the call prints none.
function printingMktemps(c) {
  if (parsed(c).some(s => /^exec\b.*(?<!2)>/s.test(s.bare))) return []
  const segs = located(c)
  return segs.filter(s => {
    const { name, storedIn } = s.command
    if (name !== 'mktemp' || /(?<!2)>/.test(s.seg) || !atTopLevel(s)) return false
    return !storedIn || segs.some(later => later.prints === s)
  })
}

// The mktemp segment that made a path: one line of the call's output is exactly that path, and the
// output has, anywhere in it, no more names that fit the template than mktemp segments that print one.
// With more, a name comes from another command, such as a listing, and can be of another session.
function mktempMade(c, path) {
  if (!c.result?.split('\n').some(l => l.trim() === path)) return null
  const made = printingMktemps(c).filter(s => fitsTemplate(s, path))
  const printed = made.flatMap(s => templates(s.command)).flatMap(({ start, name }) => c.result.match(new RegExp(`${start.includes('/') ? '(?<=/)' : ''}${name}(?![A-Za-z0-9])`, 'g')) ?? [])
  return new Set(printed).size <= made.length ? made[0] ?? null : null
}

function pathRecord(calls, path, created) {
  const target = norm(path)
  const born = Date.parse(created ?? '')
  for (const c of calls) {
    if (c.error || !inWindow(c, born)) continue
    if (c.kind === 'write') {
      if (c.written && norm(resolve(c.cwd ?? '/', expand(c.written))) === target) return { transcript: c.file, record: c.input }
    } else if (c.kind === 'shell') {
      const made = mktempMade(c, path)
      if (made) return { transcript: c.file, record: `${snippet(made.seg)} -> ${path}` }
      for (const s of located(c)) {
        if (destinations(s).some(d => norm(d) === target && isUnchanged(dirname(d), c))) return { transcript: c.file, record: snippet(s.seg) }
      }
    }
  }
  return null
}

// The time a branch was made, from the oldest entry of its reflog; NaN when there is none.
function branchCreated(repo, name) {
  const out = run('git', ['-C', repo, 'reflog', 'show', '--date=unix', '--format=%gd', `refs/heads/${name}`, '--'])
  if (out.status !== 0) return NaN
  const ts = /@\{(\d+)\}$/.exec(out.stdout.trim().split('\n').at(-1) ?? '')?.[1]
  return ts ? Number(ts) * 1000 : NaN
}

// The folder in which the repository that git finds from a folder keeps its branches, the same text for all of its
// worktrees, or an empty text when git finds none or fails. Only git knows it: a repository can stand in another one,
// also a bare one without a .git. Git is asked once for each folder, because most branches are made from the same few.
const branchFolders = new Map()
function branchFolder(folder) {
  if (!branchFolders.has(folder)) branchFolders.set(folder, run('git', ['-C', folder, 'rev-parse', '--path-format=absolute', '--git-common-dir']).stdout)
  return branchFolders.get(folder)
}

// A git command made a branch of this repository when it ran in the checkout or one of its
// worktrees (by git -C, a cd or the row's working folder) and the branch was made meanwhile. Two empty texts are no
// repository in common.
function branchRecord(calls, name, repository, created) {
  for (const c of calls) {
    if (c.kind !== 'shell' || c.error || !inWindow(c, created)) continue
    for (const { seg, command, folder: start } of located(c)) {
      const { verb, folder, options, operands } = (command.name === 'git' && !command.isUnread ? readGit(command.args, start) : null) ?? {}
      const made = verb === 'branch' ? operands[0] === name : ['worktree add', 'switch', 'checkout'].includes(verb) && options.filter(([option]) => option !== '--reason').map(([, value]) => value).join('\n') === name
      if (made && folder && isUnchanged(folder, c) && repository && branchFolder(folder) === repository) return { transcript: c.file, record: snippet(seg) }
    }
  }
  return null
}

// The last line of a build's output that names the image it wrote.
function lastImage(text) {
  return text.split('\n').filter(l => /writing image sha256:|Successfully built /.test(l)).at(-1) ?? null
}

// docker prints CreatedAt as "2026-12-21 16:00:00 +0100 CET".
function dockerTime(text) {
  const m = /^(\d{4}-\d\d-\d\d) (\d\d:\d\d:\d\d) ([+-]\d\d)(\d\d)/.exec(text ?? '')
  return m ? Date.parse(`${m[1]}T${m[2]}${m[3]}:${m[4]}`) : NaN
}

// A docker object a successful docker command of the given verbs made: one the command named
// (--name, -t or --tag) and that was created while it ran, or, for an image, one whose full id the
// command printed as the image it wrote (a cached build keeps an older creation time).
function dockerRecord(calls, id, names, verbs, flags, created) {
  const hex = id.replace(/^sha256:/, '')
  const wrote = new RegExp(`(writing image sha256:${escape(hex)}|Successfully built ${escape(hex.slice(0, 12))}\\b)`)
  for (const c of calls) {
    if (c.kind !== 'shell' || c.error || c.result === null || /Error response from daemon/.test(c.result)) continue
    for (const { seg, command: { name, args } } of located(c)) {
      const sub = args[0] === 'image' || args[0] === 'container' || args[0] === 'buildx' ? args[1] : args[0]
      if (name !== 'docker' || !verbs.includes(sub)) continue
      const named = names.some(n => n && args.some((a, i) => (flags.includes(a) && args[i + 1] === n) || flags.some(f => a === `${f}=${n}`)))
      if (named && inWindow(c, created)) return { transcript: c.file, record: snippet(seg) }
      // Only a build prints the image it wrote; a tag is an alias, and other output (another command of
      // the call, or a RUN step of the build) can name any image. So the call has to be the build alone,
      // and its last image line names the image.
      if (sub === 'build' && hex.length >= 12 && parsed(c).length === 1 && lastImage(c.result) && wrote.test(lastImage(c.result))) return { transcript: c.file, record: `${snippet(seg)} -> ${hex.slice(0, 12)}` }
    }
  }
  return null
}

// The Claude Code scratchpad of a session holds only what the session and its subagents made:
// the harness makes it as <temp>/claude-<uid>/<project>/<session id>/scratchpad, in the system
// temp folder (/tmp, or the one $TMPDIR names) and for this user.
const TEMP_ROOTS = [...new Set(['/tmp', tmpdir()].map(p => real(p)))]
function sessionFolder(sessions, path) {
  const uid = typeof process.getuid === 'function' ? process.getuid() : null
  const roots = TEMP_ROOTS.map(r => escape(`${r}/claude-${uid}/`)).join('|')
  const id = uid !== null && sessions.find(s => new RegExp(`^(${roots})[^/]+/${escape(s)}/scratchpad/[^/]+$`).test(norm(path)))
  return id ? { transcript: null, record: `a munkamenet saját mappája (${id}/scratchpad)` } : null
}

function birth(path) {
  try { return lstatSync(path).birthtime.toISOString() } catch { return null }
}

function markOwnership(report, files, sessions) {
  const calls = files.flatMap(toolCalls)
  for (const r of report.repos) {
    const repository = branchFolder(r.repo)
    for (const w of r.worktrees) w.own = sessionFolder(sessions, w.path) ?? pathRecord(calls, w.path, birth(w.path))
    for (const b of r.branches) b.own = branchRecord(calls, b.name, repository, branchCreated(r.repo, b.name))
  }
  for (const d of report.dirs) for (const e of d.entries) if (!e.error) e.own = sessionFolder(sessions, e.path) ?? pathRecord(calls, e.path, e.created)
  if (report.docker?.available) {
    for (const i of report.docker.images) i.own = dockerRecord(calls, i.id, [i.name, i.name?.replace(/:latest$/, '')], ['build', 'tag', 'commit'], ['-t', '--tag'], dockerTime(i.created))
    for (const c of report.docker.containers) c.own = dockerRecord(calls, c.id, [c.name], ['run', 'create'], ['--name'], dockerTime(c.created))
  }
  report.transcripts = files
}

// One key per listed object, so two inventories can be compared.
function keys(report) {
  const list = []
  for (const r of report.repos) {
    for (const w of r.worktrees) list.push(`worktree ${w.path}`)
    for (const b of r.branches) list.push(`branch ${r.repo} ${b.name}`)
  }
  for (const d of report.dirs) for (const e of d.entries) list.push(`entry ${e.path}`)
  if (report.docker) {
    for (const i of report.docker.images) list.push(i.dangling ? `image ${i.id}` : `image ${i.id} ${i.name}`)
    for (const c of report.docker.containers) list.push(`container ${c.id}`)
  }
  return list
}

function compare(before, after) {
  const was = new Set(keys(before))
  const now = new Set(keys(after))
  return { gone: [...was].filter(k => !now.has(k)), added: [...now].filter(k => !was.has(k)) }
}

const own = o => (o.own === undefined ? '' : ` own=${o.own ? 'yes' : 'no'}`)

function users(list) {
  return list === null ? 'unknown' : list.length ? list.join(',') : 'no'
}

function text(report) {
  const lines = []
  for (const r of report.repos) {
    lines.push(`worktrees of ${r.repo} (${r.worktrees.length})`)
    for (const w of r.worktrees) lines.push(`  ${w.path}  branch=${w.branch ?? 'detached'} changes=${w.changes ?? 'unknown'} locked=${w.locked ? 'yes' : 'no'} prunable=${w.prunable ? 'yes' : 'no'} inUse=${users(w.inUse)}${own(w)}`)
    lines.push(`branches of ${r.repo} (${r.branches.length})`)
    for (const b of r.branches) lines.push(`  ${b.name}  worktree=${b.worktree ?? '-'}${own(b)}`)
  }
  for (const d of report.dirs) {
    lines.push(`entries of ${d.dir} (${d.error ?? d.entries.length})`)
    for (const e of d.entries) lines.push(e.error ? `  ${e.path}  error=${e.error}` : `  ${e.path}  type=${e.type} ageDays=${e.ageDays} inUse=${e.type === 'dir' ? users(e.inUse) : '-'}${own(e)}`)
  }
  if (report.docker) {
    if (!report.docker.available) lines.push(`docker: unavailable (${report.docker.reason})`)
    else {
      lines.push(`docker images (${report.docker.images.length})`)
      for (const i of report.docker.images) lines.push(`  ${i.id}  name=${i.name ?? '-'} dangling=${i.dangling ? 'yes' : 'no'} created=${i.created} size=${i.size} containers=${i.containers}${own(i)}`)
      lines.push(`docker containers not running (${report.docker.containers.length})`)
      for (const c of report.docker.containers) lines.push(`  ${c.id}  name=${c.name} state=${c.state} created=${c.created} image=${c.image}${own(c)}`)
    }
  }
  if (report.transcripts) {
    const owned = []
    for (const r of report.repos) {
      for (const w of r.worktrees) if (w.own) owned.push([`worktree ${w.path}`, w.own])
      for (const b of r.branches) if (b.own) owned.push([`branch ${r.repo} ${b.name}`, b.own])
    }
    for (const d of report.dirs) for (const e of d.entries) if (e.own) owned.push([`entry ${e.path}`, e.own])
    if (report.docker?.available) {
      for (const c of report.docker.containers) if (c.own) owned.push([`container ${c.id}`, c.own])
      for (const i of report.docker.images) if (i.own) owned.push([`image ${i.id}`, i.own])
    }
    lines.push(`transcripts read: ${report.transcripts.length} (the --json output lists them)`)
    lines.push(`own by record (${owned.length})`, ...owned.map(([k, o]) => `  ${k}  record: ${o.record}`))
  }
  if (report.compare) {
    lines.push(`gone since --before (${report.compare.gone.length})`, ...report.compare.gone.map(k => `  ${k}`))
    lines.push(`new since --before (${report.compare.added.length})`, ...report.compare.added.map(k => `  ${k}`))
  }
  return lines.join('\n')
}

function main() {
  let opt
  try { opt = parseArgs(process.argv.slice(2)) } catch (error) {
    process.stderr.write(`${error.message}\n${usage}`)
    process.exit(2)
  }
  if (opt.help) { process.stdout.write(usage); return }
  try { list(opt) } catch (error) {
    process.stderr.write(`${error.message}\n`)
    process.exit(1)
  }
}

function list(opt) {
  const before = opt.before ? JSON.parse(readFileSync(opt.before, 'utf8')) : null
  const dirs = processDirectories()
  const now = Date.now()
  const report = {
    repos: opt.repos.map(repo => ({ repo, worktrees: worktrees(repo, dirs), branches: branches(repo) })),
    dirs: opt.dirs.map(dir => entries(dir, dirs, now)),
    docker: opt.docker ? docker() : null,
  }
  const files = [...opt.sessions.flatMap(sessionTranscripts), ...opt.transcripts].flatMap(withSubagents)
  if (files.length) markOwnership(report, [...new Set(files)], opt.sessions.map(s => (s === 'current' ? process.env.CLAUDE_CODE_SESSION_ID : s)))
  if (before) report.compare = compare(before, report)
  process.stdout.write((opt.json ? JSON.stringify(report, null, 2) : text(report)) + '\n')
}

main()
