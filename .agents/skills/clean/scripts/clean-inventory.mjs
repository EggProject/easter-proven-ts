#!/usr/bin/env node
// Read-only inventory of the leftovers an agent may have to clean up: linked
// worktrees and local branches of the given repositories, the entries of the
// given folders, and the Docker objects that are not in use. It never deletes
// anything: the agent decides what is its own and removes it by exact name.
// With --session or --transcript it also reads the agent's transcripts (Claude Code
// JSONL, the subagents' too) and marks every listed object that a recorded tool call
// created: that call is the record that the object is the agent's own.
import { spawnSync } from 'node:child_process'
import { existsSync, lstatSync, readdirSync, readFileSync, realpathSync } from 'node:fs'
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

const SKEW_MS = 1000

// Every tool call of a transcript as { file, kind, input, written, result, error, time, end, cwd }:
// kind is write (the Write tool, written is its path), code (a REPL script) or shell (a command),
// result is the text the call printed, time is when the call was made and end when its result
// came. Claude Code also writes each shell command a REPL script runs as a shell call of its own,
// with its output in toolUseResult.stdout, so a script's commands are read there.
function toolCalls(file) {
  const calls = new Map()
  // A REPL script's shell rows are written after their command ran, so such a command ran after
  // the latest script call before its row, and before the row itself.
  let scriptStart = NaN
  for (const line of readFileSync(file, 'utf8').split('\n')) {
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
        calls.set(block.id, { file, kind, input: kind === 'write' ? `write(${text(i.file_path)})` : text(i.code) || text(i.command) || text(i.cmd), written: kind === 'write' ? text(i.file_path) || null : null, result: '', done: false, error: false, time: virtual && Number.isFinite(scriptStart) ? Math.min(scriptStart, time) : time, end: time, cwd: typeof row.cwd === 'string' ? row.cwd : null })
      } else if (block?.type === 'tool_result') {
        const c = calls.get(block.tool_use_id)
        if (!c) continue
        const stdout = typeof row.toolUseResult?.stdout === 'string' ? row.toolUseResult.stdout : ''
        c.result += resultText(block.content) + (stdout ? '\n' + stdout : '')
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
  /<<<|<<(?<tabs>-?)(?:[ \t]|\\\n)*(?<document>(?:\\[^]|'[^']*'|"[^"]*"|[^\s;&|<>()'"\\])+)/, /&&|\|\||>&/,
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

// The commands (segments) of a call's shell text, read once from left to right. Comments, the bodies of
// here-documents, the backslash and newline that join two lines, and the words that open, divide or close a
// block are left out. A here-document without an end takes the rest of the text, and a segment << stands for
// it, because the << of arithmetic is read as such a document and hides commands that ran. Each segment has
// seg, its text; start and end, where it stands in the call; bare, seg without its quoted text; open, the
// blocks and quotes it stands in; apart, whether a pipe or an & runs it in a process of its own; and sure, whether it ran when the call
// succeeded: not after a ||, which runs only when its left side failed, not after a segment that ends its
// shell, not after a !, not inside a condition, a loop or a function body, and after a && only
// when a skip would have failed the call.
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
  let body = false // whether the next { or ( opens a function body
  const top = () => open.at(-1)
  const maybe = () => skipped || negated || Boolean(top().maybe)
  const add = (text, bare = text) => {
    if (!seg) segs.push(seg = { seg: '', bare: '', start, open: [...open], op, apart: op.token === '|', chained: top().chained, maybe: maybe() })
    seg.seg += text
    if (text.trim()) seg.end = at
    if (top().end !== '"') seg.bare += bare
  }
  const enter = (end, block = {}) => open.push({ end, substitution: block.substitution, apart: op.token === '|', maybe: block.maybe || maybe() || top().chained, list: segs.length })
  const separate = token => {
    // Right after a && or a |, a newline only continues the line.
    if (token === '\n' && !seg && ['&&', '|'].includes(op.token)) return
    if (token === '|' && seg) seg.apart = true
    if (token === '&') for (const s of segs.slice(top().list)) { s.apart = true; s.maybe ||= s.chained }
    if (token === '||' || (seg && ENDS_SHELL.test(seg.bare) && !failsCall(seg))) skipped = true
    // A pipe or an & behind a block puts an exit in that block in a process of its own.
    if (['|', '&'].includes(token) && segs.slice(top().list).some(s => ENDS_SHELL.test(s.bare))) skipped = true
    if (token !== '|') top().chained = token === '&&'
    if ([';', '\n', '&'].includes(token)) top().list = segs.length
    seg = null
    negated = false
    op = { token, depth: open.length }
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
    else if (groups.document) { documents.push(groups); if (seg) seg.end = at }
    else if (token === '\n') {
      for (const d of documents.splice(0)) {
        at = documentEnd(input, at, d)
        if (at !== -1) continue
        seg = null
        op = { token }
        add('<<')
        return judged(segs)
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
      open.pop()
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
  return judged(segs)
}

// Where the last line of a here-document's body ends, or -1 when it has none, or its word a newline or a backslash
// between quotes. When no part of the word is quoted, a backslash joins two lines of the body too.
function documentEnd(input, at, { tabs, document }) {
  const word = document.replace(/'([^']*)'|\\\n|\\(.)|"/g, '$1$2')
  if (word.includes('\n') || /"[^"]*\\/.test(document)) return -1
  const joined = word === document.replaceAll('\\\n', '') ? '(?<!(?<!\\\\)(?:\\\\\\\\)*\\\\\\n)' : ''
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
// The words of a shell segment, with quotes removed; a word can join quoted and bare parts ('/a b'/x). What stands in
// a $( ) or ` ` is one part, because its words are those of another command. A quote or a $( ) is open at the end of a
// segment when the $( ) holds more than one command.
const OUTPUT = String.raw`\$\((?:[^()]|\([^()]*\))*\)`
const WORDS = new RegExp(String.raw`(?:\\[^]|\$'(?:\\[^]|[^\\'])*'|${OUTPUT}?|${'`[^`]*`?'}|'[^']*'|"(?:\\[^]|${OUTPUT}|[^"\\])*"?|\\$|[^\s'"\\])+`, 'g')
const words = seg => (seg.match(WORDS) ?? []).map(w => w.replace(/'([^']*)'|"([^"]*)"/g, (_, a, b) => a ?? b))
const norm = path => join(real(dirname(path)), basename(path))
// A path with a variable, the output of a command, a backslash or a { in it is unknown, and so is one with a < or a >,
// where a redirection begins right behind the word. One that begins with a ~ is unknown because locate() has already
// replaced each ~ that a shell expands, and one with a = because zsh looks for a program of that name. A .. stays in
// the path, for real().
const absolute = (p, dir) => (typeof p !== 'string' || !p || /^[~=]|[$`\\{<>]/.test(p) ? null : p.startsWith('/') ? p : dir ? `${dir}/${p}` : null)

// The command a segment runs, with its arguments: the first word after variable assignments
// and prefixes such as sudo or env. A word later in the segment (echo mkdir x) is no command.
// A segment that only stores an output, name=$(command), runs that command, and storedIn is the name.
function command(seg) {
  const bare = seg.trim()
  const [, storedIn = null, , inner] = /^(\w+)=("?)\$\(([^()]*)\)\2$/.exec(bare) ?? []
  const w = words(inner ?? bare)
  let k = 0
  while (k < w.length && (/^\w+=(?!.*(?:\$\(|`))/.test(w[k]) || ['sudo', 'env', 'command', 'time', 'nohup', 'exec'].includes(w[k]))) k++
  return { cmd: w[k] ?? '', args: w.slice(k + 1).filter(a => !/^\d?>/.test(a)), storedIn }
}

// Options whose next word is their value, per command, so the value is not read as a path.
const VALUE_OPTIONS = {
  mkdir: ['-m', '--mode'], touch: ['-t', '-d', '-r', '--date', '--reference'],
  cp: ['-S', '--suffix'], mv: ['-S', '--suffix'], ln: ['-S', '--suffix'], install: ['-m', '-o', '-g', '--mode', '--owner', '--group'],
}

// The paths a shell segment creates: the targets of mkdir and touch, the destination of cp, mv,
// ln and install (and the copy under it when it is a folder), the folder of git clone and git
// worktree add, the output of curl, wget and unzip, and a > or >> redirection outside quotes.
// Sources, read paths and deleted paths are not among them.
function destinations({ seg, bare, dir }) {
  const found = []
  for (const m of bare.matchAll(/(?<![=>-])>>?\s*([^\s&|;<>()]+)/g)) found.push(absolute(m[1], dir))
  const { cmd, args } = command(seg)
  if (cmd === 'git') {
    let base = dir
    const rest = []
    for (let i = 0; i < args.length; i++) {
      if (args[i] === '-C') base = absolute(args[++i], dir)
      else if (args[i] === '-c') i++
      else rest.push(args[i])
    }
    if (rest[0] === 'clone') {
      const pos = rest.slice(1).filter(a => !a.startsWith('-'))
      if (pos.length >= 2) found.push(absolute(pos.at(-1), base))
      else if (pos.length === 1) found.push(absolute(basename(pos[0]).replace(/\.git$/, ''), base))
    } else if (rest[0] === 'worktree' && rest[1] === 'add') {
      const a = rest.slice(2)
      for (let i = 0; i < a.length; i++) {
        if (['-b', '-B', '--reason'].includes(a[i])) { i++; continue }
        if (a[i].startsWith('-')) continue
        found.push(absolute(a[i], base))
        break
      }
    }
    return found.filter(Boolean)
  }
  const value = (...names) => { const i = args.findIndex(a => names.includes(a)); return i === -1 ? null : args[i + 1] }
  if (cmd === 'curl') return [...found, absolute(value('-o', '--output'), dir)].filter(Boolean)
  if (cmd === 'wget') return [...found, absolute(value('-O'), dir)].filter(Boolean)
  if (cmd === 'unzip') return [...found, absolute(value('-d'), dir)].filter(Boolean)
  if (!['mkdir', 'touch', 'cp', 'mv', 'ln', 'install'].includes(cmd)) return found.filter(Boolean)
  const skip = VALUE_OPTIONS[cmd]
  const pos = []
  let target = null
  for (let i = 0; i < args.length; i++) {
    if (args[i] === '-t' && cmd !== 'touch') { target = args[++i]; continue }
    if (skip.includes(args[i])) { i++; continue }
    if (!args[i].startsWith('-')) pos.push(args[i])
  }
  if (cmd === 'mkdir' || cmd === 'touch') found.push(...pos.map(p => absolute(p, dir)))
  else if (target) found.push(...pos.map(p => absolute(`${target}/${basename(p)}`, dir)))
  else if (pos.length >= 2) {
    const d = pos.at(-1)
    found.push(absolute(d, dir), ...pos.slice(0, -1).map(p => absolute(`${d}/${basename(p)}`, dir)))
  }
  return found.filter(Boolean)
}

// --- The certain text of a call ----------------------------------------------------------
// A variable, a ~ and the folder of a cd are used only in the certain text of a call: from its start up to the first
// form that is not written down here. bash and zsh read these forms the same way, and none of them changes a variable
// or the folder except as locate() follows it. A form that is written down here wrongly can still make a value wrong, so
// two more rules look at the text in another way: the certain text ends where segments() reads another command, and a
// variable that two places of the call can set, or a folder beside a cd that locate() did not follow, is unknown.

// The parts of a word. ${name=text} and $name[text] are none, because they can set a variable. A $( ) changes
// nothing outside, whatever command it holds, but a bracket, a comment, a << or a case in it can hide its end. Behind a
// wrong ${ } bash goes on in the next line, so ${1x}, ${#name%text} and ${name/} are none either.
const CHARACTER = String.raw`[\w./:@%+,=^~*?\[\]{}!-]|\\[^\n]|(?<=[\w./-])#`
const NAME = String.raw`(?:\d+|[A-Za-z_]\w*(?:\[\d+\])?)`
const VARIABLE = String.raw`\$(?:[?#$!@*]|\w+(?!\w)|\{(?:[?#!@*]|#?${NAME}|${NAME}(?:(?:%%?|##?|:?-)[\w./:@%+,*?-]*|/[\w./:@%+,*?-]+))\})(?!\[)`
const SINGLE = `'[^']*'`
const BACKTICK = '`[^`\\\\#()<\'"]*`'
const quoted = inner => String.raw`[^"\\$${'`'}]|\\[^\n]|\$(?=[\s"|)])|${VARIABLE}|${inner}`
const substitution = inner => String.raw`\$\((?!case\b)(?:${CHARACTER}|(?:[\s;|&>]|<(?!<))(?!case\b)|${SINGLE}|"(?:${quoted(inner)})*"|${VARIABLE}|${inner})*\)`
const SUBSTITUTION = substitution(substitution('(?!)'))
const DOUBLE = `"(?:${quoted(SUBSTITUTION)})*"`
const CALCULATION = String.raw`\$\(\((?:[\d\s+*<>-]|\$\w+|\$\{\w+\})*\)\)`
const WORD = String.raw`(?![{}](?:[\s;|&)]|$))(?:${[CHARACTER, SINGLE, DOUBLE, VARIABLE, SUBSTITUTION, CALCULATION, BACKTICK].join('|')})+`

// What stands around the words. A backslash and newline is a blank only behind a blank.
const BLANK = String.raw`(?:[ \t]|(?<=(?<!\\)[ \t])\\\n)`
const REDIRECTION = String.raw`(?<!\})(?:\d*>&\d(?![^\s;|&)])|(?:\d*(?:>>?|<<<|<)|&>)(?!!)[ \t]*${WORD})`
const DOCUMENT = String.raw`(?<!\})\d*<<-?[ \t]*(?:\w+|'\w+'|"\w+")(?![^\s;|&)<>])`
const FORMS = Object.fromEntries(Object.entries({
  blanks: String.raw`${BLANK}*(?:(?<=^|[ \t]\\\n|(?<!\\)[\s;|&(])#[^\n]*)?`,
  opening: String.raw`(?:if|then|else|elif|while|until|do|!|\{)(?=\s)|\((?!\s*\)|\()|case${BLANK}+${WORD}${BLANK}+in(?=\s)`,
  closing: String.raw`(?:fi|done|esac|\})(?![^\s;|&)])`, pattern: String.raw`\s*\(?${BLANK}*${WORD}(?:${BLANK}*\|${BLANK}*${WORD})*${BLANK}*\)${BLANK}*`,
  command: String.raw`(?!\d*[<>])${WORD}(?:${BLANK}*(?:${REDIRECTION}|${DOCUMENT})|${BLANK}+${WORD})*`, redirections: `(?:${BLANK}*(?:${REDIRECTION}|${DOCUMENT}))+`,
  separator: String.raw`&&|\|\||;;|;(?![&|])|\n|\|(?!&)|&(?![>|!])|\)`,
}).map(([name, form]) => [name, new RegExp(form, 'y')]))
const PARTS = new RegExp(`(?<redirection>${REDIRECTION})|(?<document>${DOCUMENT})|${WORD}`, 'g')
const DOCUMENT_TEXT = new RegExp(`^(?:"|${quoted(SUBSTITUTION)})*$`)

const oneOf = (flags, ...lists) => new RegExp(`^(?:${lists.map(list => list.source).join('|')})$`, flags)

// The builtins and reserved words of bash and zsh that can set a variable, change the folder, define a command, run
// further text or change how the text behind them is read, and with which words some of them do nothing of that.
const CHANGES = oneOf('',
  /\.|alias|autoload|bg|bind|bindkey|break|builtin|bye|caller|cd|chdir|command|comp\w+|continue|coproc|declare|dirs|disable|disown|echot[ci]|emulate|enable|eval|exec/,
  /export|fc|fg|float|for|foreach|function|functions|getln|getopts|hash|history|integer|let|limit|local|log|logout|mapfile|nocorrect|noglob|popd|print/,
  /printf|private|pushd|pushln|r|read|readarray|readonly|rehash|repeat|sched|select|set|setopt|shift|shopt|source|suspend|test|time|trap|ttyctl|typeset/,
  /unalias|unfunction|unhash|unlimit|unset|unsetopt|vared|wait|zcompile|zformat|zle|zmodload|zparseopts|zregexparse|zstyle/,
)
const OPERAND = String.raw`(?:[\w./:@%+,-]|\$[?#]|${SINGLE}|${DOUBLE})+`
const CHANGES_NOTHING = oneOf('s',
  new RegExp(String.raw`(?:test|\[) (?:! )?(?:-[a-suw-zA-QS-Z] ${OPERAND}|${OPERAND}(?: (?:[!=]?=|-[a-z]{2}) ${OPERAND})?)(?: \])?`),
  /printf (?:'(?!-)(?:[^%'\\]|\\[^%]|%%|%[-\d.]*[bs])*'|"(?!-)(?:[^%"\\$`]|\\[^%]|%%|%[-\d.]*[bs])*")(?: .*)?|wait(?: (?:\d+|\$!))*|set [-+][eux]+(?:o pipefail)?/,
)

// The variables that a shell sets or changes by itself, or reads to split or find something: the names in the manuals
// of bash 5.3 and zsh 5.9 and in the lists of both shells, in any letter case, because zsh ties path to PATH. An
// assignment does not tell their value, and it can change how the text behind it is read.
const SHELL_VARIABLE = oneOf('i',
  /\d\w*|_|\w+_PID|(?:BASH|COMP|DIRSTACK|EPOCH|HIST|HOST|PROMPT|READLINE|TRY_BLOCK|ZLE|ZSH|dis_|zcurses)\w*|ARGC|argv|BAUD|CDPATH|COLUMNS|COPROC/,
  /CPUTYPE|EGID|ERRNOS?|EUID|FIGNORE|FPATH|FUNCNAME|FUNCNEST|GID|GLOBSORT|GROUPS|HOME|IFS|KEYBOARD_HACK|KEYTIMEOUT|LINENO|LINES|LISTMAX|LOGCHECK/,
  /LOGNAME|MACHTYPE|MAILCHECK|MAILPATH|MANPATH|MAPFILE|MATCH|MBEGIN|MEND|MODULE_PATH|NULLCMD|OLDPWD|OPTARG|OPTERR|OPTIND|OSTYPE|PATH|PIPESTATUS/,
  /POSIXLY_CORRECT|PPID|PS\d|PSVAR|PWD|RANDOM|READNULLCMD|REPLY|RPROMPT\d*|RPS\d|SAVEHIST|SECONDS|SHELL|SHELLOPTS|SHLVL|SPROMPT|SRANDOM|TERM|TIMEFMT|TMOUT/,
  /TMPPREFIX|TTY|TTYIDLE|UID|USERNAME|VENDOR|WATCH|WATCHFMT|WORDCHARS|ZPCRE_OP|aliases|builtins|commands|funcfiletrace|funcsourcetrace|funcstack/,
  /functions|functions_source|functrace|galiases|jobdirs|jobstates|jobtexts|keymaps|langinfo|modules|nameddirs|options|parameters|patchars/,
  /reswords|saliases|signals|status|sysparams|termcap|terminfo|userdirs|usergroups|widgets/,
)

// The longest call with a certain text. The longest of 97,000 recorded calls has 71,000 characters, and with 8,000,000
// the expressions here need more memory than the engine gives them, which ends the script with an error.
const CERTAIN_TEXT_LIMIT = 100_000

// Whether a command is known: it has a plain name that is none of CHANGES, or stands in CHANGES_NOTHING with its
// words. Or it is what locate() follows, with no word before it: a program in a folder that a variable names, a cd,
// or an assignment, an export or a for that sets no SHELL_VARIABLE.
function isKnown(text, parts, words) {
  const first = words.findIndex(word => !/^\w+=/.test(word) && word !== 'time')
  const [name, ...rest] = words.slice(first)
  const isFree = word => /^\w+(?:=|$)/.test(word) && !SHELL_VARIABLE.test(word.split('=')[0])
  if (first === -1) return parts.length === 1 && isFree(name)
  if (first === 0) {
    // A redirection can fail, and then the command does not run.
    if (/^(?:cd|export)$/.test(name) && /[<>](?!&[12]|\s*\/dev\/null(?![^\s)]))/.test(text)) return false
    if (name === 'cd' || /^(?:\$\w+|\$\{\w+\}|"\$\w+|"\$\{\w+\})\/[\w./+-]*"?$/.test(name)) return true
    if (name === 'for') return isFree(rest[0] ?? '') && !rest[0].includes('=') && rest[1] === 'in'
    if (name === 'export') return rest.every(isFree)
  }
  return (/^[\w./:][\w./+-]*$/.test(name) && !CHANGES.test(name)) || CHANGES_NOTHING.test([name, ...rest].join(' '))
}

// The certain text of a call: its commands, end, where it ends, always behind a whole command, and outside, the call
// with blanks in the place of its here-documents. A calculation can fail, and then bash goes on in the next line, so
// the certain text ends with its line.
function certainText(input) {
  const commands = []
  const documents = []
  let at = 0
  let end = 0
  let outside = input
  let isCalculated = false
  const next = form => {
    FORMS[form].lastIndex = at
    const [found = ''] = FORMS[form].exec(input) ?? []
    at += found.length
    isCalculated ||= found.includes('$((')
    return found
  }
  // What can stand next: a command, the pattern of a case, or only what stands behind a closed block.
  reading: for (let state = 'command'; input.length <= CERTAIN_TEXT_LIMIT;) {
    next('blanks')
    if (state === 'pattern' && next('pattern')) state = 'command'
    const opening = state === 'command' ? next('opening') : ''
    if (opening.startsWith('case')) state = 'pattern'
    if (opening) continue
    if (state !== 'closed' && next('closing')) state = 'closed'
    const text = state === 'pattern' ? '' : next(state === 'command' ? 'command' : 'redirections')
    const parts = [...text.matchAll(PARTS)]
    const words = parts.filter(({ groups }) => !groups.redirection && !groups.document).map(([word]) => word)
    if (state === 'command' && text && !isKnown(text, parts, words)) break
    if (text) commands.push({ text, words, start: at - text.trimStart().length, end: at })
    documents.push(...parts.filter(({ groups }) => groups.document).map(([word]) => word))
    if (documents.length && text.includes('\n')) break
    next('blanks')
    const separator = next('separator')
    if (!separator && at === input.length && !documents.length) end = at
    if (!separator || (separator === '\n' && isCalculated)) break
    for (const document of separator === '\n' ? documents.splice(0) : []) {
      const [, tabs, quote, word] = /<<(-?)\s*(['"]?)(\w+)/.exec(document)
      const last = new RegExp(`^${tabs && '\\t*'}${word}(?:\\n|$(?![^]))`, 'gm')
      last.lastIndex = at
      const found = last.exec(input)
      if (!found || !(quote || DOCUMENT_TEXT.test(input.slice(at, found.index)))) break reading
      outside = outside.slice(0, at) + ' '.repeat(last.lastIndex - at) + input.slice(last.lastIndex)
      at = last.lastIndex
    }
    state = { ')': 'closed', ';;': 'pattern' }[separator] ?? 'command'
    if (!documents.length) end = at
  }
  return { commands: commands.filter(command => command.end <= end), end, outside }
}

// A value that every shell reads as itself, also without quotes around it.
const PLAIN = /^[\w./,:@%+-]*$/

// The text of a certain command with the values of its variables, and home in the place of each ~ that a shell
// expands. A $name before a : or a letter outside ASCII stays, because zsh reads more than the name there.
const filled = (...forms) => new RegExp([String.raw`\\[^]|\$"`, ...forms, `(?<output>${SUBSTITUTION})`, String.raw`\$(?:(?<name>\w+)(?![\w[:\u0080-\uffff])|\{(?<braced>\w+)\})`].join('|'), 'g')
const FILLED_DOUBLE = filled()
const FILLED = filled(SINGLE, `(?<double>${DOUBLE})`, String.raw`(?<=^\s*(?:\w+=)?|[\s<>])~(?=[/\s]|$)`)
function fill(text, variables, home, form = FILLED) {
  return text.replace(form, (whole, ...rest) => {
    const { double, output, name, braced } = rest.at(-1)
    if (double) return `"${fill(double.slice(1, -1), variables, home, FILLED_DOUBLE)}"`
    if (output) return `$(${fill(output.slice(2, -1), variables, home)})`
    const value = whole === '~' ? home : variables.get(name ?? braced)
    return typeof value === 'string' ? value : whole
  })
}

// Whether the values in a command of the certain text decide if it changes something: its name is still unknown, or it
// calculates with more than numbers. A calculation that begins with a / fails in both shells.
const isDoubtful = text => /^\s*"?\$\{?\w+\}?\//.test(text) || /\$\(\((?!\/)[\d\s+*<>-]*[^\d\s+*<>)-]/.test(text)

// The places in a text that can set a variable, found without reading the text: the name before an operator that
// assigns or counts, behind one that counts, behind a for or a select, or at the end of an option such as -vname.
const settingPlaces = (name, text) => text.match(new RegExp(String.raw`(?<![\w$])${name}(?:\+\+|--|\s*[-+*/%&|^:<>]{0,2}=)|(?:\+\+|--)${name}\b|\b(?:for|select)\s+${name}\b|(?<=\s-\w+)${name}\b`, 'g'))?.length ?? 0

// How often a word that changes the folder stands in a text outside $( ) and ` `.
const OUTPUTS = new RegExp(`${SUBSTITUTION}|${BACKTICK}`, 'g')
const moves = text => text.replace(OUTPUTS, '').match(/(?<![\w./-])(?:cd|chdir|pushd|popd)(?![\w./-])/g)?.length ?? 0

// The commands of the certain text by the segment that each begins, and the offset where the certain text ends: at the
// latest where segments() and certainText() read the call in two ways.
function agreed(segs, { commands, end }) {
  const found = new Map()
  let i = 0
  for (const command of commands) {
    while (segs[i]?.end <= command.start) i++ // the word and the patterns of a case
    const first = segs[i]
    while (segs[i + 1]?.start < command.end && substituted(segs[i + 1])) i++
    if (first?.start !== command.start || segs[i].end !== command.end) return { found, end: command.start }
    found.set(first, command)
    i++
  }
  return { found, end }
}

// Each segment of a shell call that surely ran, with the folder it runs in: the transcript row's working folder,
// changed by the cd commands before it. It is unknown outside the certain text, inside $( ), after a cd that may not
// have run or may have failed, and after the end of a block or a pipe with a cd in it. A variable is known when only one
// place of the call can set it, and that place surely gave it a plain value at the top level of the call, or stored the
// output of a mktemp segment in it. prints is that segment when a command prints the variable alone. An unknown variable
// stays in the text.
function* locate(c) {
  const certain = certainText(c.input)
  let { found, end } = agreed(parsed(c), certain)
  const variables = new Map()
  const home = PLAIN.test(homedir()) ? homedir() : null
  const isFollowed = moves(certain.outside.slice(0, end)) === [...found.values()].filter(({ words }) => words[0] === 'cd').length
  let dir = isFollowed ? c.cwd : null
  let cdBlock = null
  for (const s of parsed(c)) {
    if (found.has(s) && isDoubtful(fill(found.get(s).text, variables, home))) end = Math.min(end, s.start)
    if (s.start >= end || (cdBlock && !s.open.includes(cdBlock))) dir = null
    const known = s.start < end && found.get(s)
    const filledIn = text => known ? fill(text, variables, home) : text
    const seg = filledIn(s.seg)
    const placed = { ...s, seg, bare: filledIn(s.bare), dir: substituted(s) ? null : dir }
    const [name, ...rest] = known ? known.words.map(word => words(filledIn(word)).join(' ')) : []
    const { cmd } = command(seg)
    // With another word behind it, an assignment holds for one command.
    const stored = !s.sure || !atTopLevel(s) ? [] : name === 'export' ? rest : rest.length ? [] : [name]
    for (const [, variable, value] of stored.map(word => /^(\w+)=(.*)$/s.exec(word)).filter(Boolean)) {
      const kept = cmd === 'mktemp' ? placed : PLAIN.test(value) ? value : null
      if (!variables.has(variable)) variables.set(variable, settingPlaces(variable, certain.outside) === 1 ? kept : null)
    }
    if (name === 'cd') {
      const to = isFollowed && s.sure && !s.apart && rest.length === 1 && !/^[-+]/.test(rest[0]) ? absolute(rest[0], dir) : null
      // A cd to a folder that is not there failed, and the call may have gone on in the old one. A cd takes a .. out of
      // the text, and bash looks at the folder before it too.
      dir = to && [to, resolve(to)].every(path => existsSync(`${path}/.`)) ? resolve(to) : null
      cdBlock = s.open.at(-1)
    } else if (s.sure) {
      const [, , , printed, braced] = /^\s*(?:echo|printf\s+(['"])%s\\n\1)\s+("?)\$(?:(\w+)|\{(\w+)\})\2\s*$/.exec(seg) ?? []
      yield Object.assign(placed, { prints: known && atTopLevel(s) ? variables.get(printed ?? braced) : null })
    }
  }
}

// A record counts only when the object was made while the call ran: not before the call was written
// (a call row is written before its command runs), and at most a second after its result. A call that
// failed, or whose result never came, counts for nothing.
const inWindow = (c, born) => c.done && !c.error && Number.isFinite(born) && born > 0 && Number.isFinite(c.time) && born >= c.time && born <= c.end + SKEW_MS

// The templates of a mktemp segment: start is the text before the Xs, and name matches the names it can
// make (the Xs become random letters and digits), but not the template itself. A mktemp with -t, also in a
// group such as -dt, or --tmpdir has none: on macOS -t takes the word as a prefix and keeps its Xs, and
// --tmpdir names the folder.
function templates(seg) {
  const { args } = command(seg)
  if (args.some(a => /^-(?:[A-Za-z]*|-)t/.test(a))) return []
  return args.map(a => /^(.*?)(X{3,})$/.exec(a)).filter(Boolean)
    .map(([, start, random]) => ({ start, name: `${escape(basename(start + 'X').slice(0, -1))}(?!${random})[A-Za-z0-9]{${random.length}}` }))
}

// Whether a path fits a template of a mktemp segment, in the template's folder.
function fitsTemplate({ seg, dir }, path) {
  return templates(seg).some(({ start, name }) => {
    if (!new RegExp(`^${name}$`).test(basename(path))) return false
    const folder = absolute(dirname(start + 'X'), dir)
    return !start.includes('/') || (folder !== null && norm(folder) === norm(dirname(path)))
  })
}

// The mktemp segments of a call that print their path: at the top level and not redirected, and, when
// the path is stored in a variable, with a later echo or printf of that variable alone. An exec can
// redirect the output of the whole call, so with such an exec the call prints none.
function printingMktemps(c) {
  if (parsed(c).some(s => /^exec\b.*(?<!2)>/s.test(s.bare))) return []
  const segs = located(c)
  return segs.filter(s => {
    const { cmd, storedIn } = command(s.seg)
    if (cmd !== 'mktemp' || /(?<!2)>/.test(s.seg) || !atTopLevel(s)) return false
    return !storedIn || segs.some(later => later.prints === s)
  })
}

// The mktemp segment that made a path: one line of the call's output is exactly that path, and the
// output has, anywhere in it, no more names that fit the template than mktemp segments that print one.
// With more, a name comes from another command, such as a listing, and can be of another session.
function mktempMade(c, path) {
  if (!c.result.split('\n').some(l => l.trim() === path)) return null
  const made = printingMktemps(c).filter(s => fitsTemplate(s, path))
  const printed = made.flatMap(s => templates(s.seg)).flatMap(({ start, name }) => c.result.match(new RegExp(`${start.includes('/') ? '(?<=/)' : ''}${name}(?![A-Za-z0-9])`, 'g')) ?? [])
  return new Set(printed).size <= made.length ? made[0] ?? null : null
}

function pathRecord(calls, path, created) {
  const target = norm(path)
  const born = Date.parse(created ?? '')
  for (const c of calls) {
    if (c.error || !inWindow(c, born)) continue
    if (c.kind === 'write') {
      const p = absolute(expand(c.written ?? ''), c.cwd)
      if (p && norm(p) === target) return { transcript: c.file, record: c.input }
    } else if (c.kind === 'shell') {
      const made = mktempMade(c, path)
      if (made) return { transcript: c.file, record: `${snippet(made.seg)} -> ${path}` }
      for (const s of located(c)) {
        if (destinations(s).some(d => norm(d) === target)) return { transcript: c.file, record: snippet(s.seg) }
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

// A git command made a branch of this repository when it ran in the checkout or one of its
// worktrees (by git -C, a cd or the row's working folder) and the branch was made meanwhile.
function branchRecord(calls, name, folders, created) {
  const inRepo = d => { if (!d) return false; const r = norm(d); return folders.some(f => r === f || r.startsWith(f + '/')) }
  for (const c of calls) {
    if (c.kind !== 'shell' || c.error || !inWindow(c, created)) continue
    for (const { seg, dir } of located(c)) {
      const { cmd, args } = command(seg)
      if (cmd !== 'git') continue
      let where = dir
      const rest = []
      for (let i = 0; i < args.length; i++) {
        if (args[i] === '-C') where = absolute(args[++i], where)
        else if (args[i] === '-c') i++
        else rest.push(args[i])
      }
      const [verb, ...a] = rest
      const made = (verb === 'worktree' && a[0] === 'add' && a.some((x, i) => ['-b', '-B'].includes(x) && a[i + 1] === name))
        || (verb === 'switch' && a.some((x, i) => ['-c', '-C', '--create', '--force-create'].includes(x) && a[i + 1] === name))
        || (verb === 'checkout' && a.some((x, i) => ['-b', '-B'].includes(x) && a[i + 1] === name))
        || (verb === 'branch' && a[0] === name)
      if (made && inRepo(where)) return { transcript: c.file, record: snippet(seg) }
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
    if (c.kind !== 'shell' || c.error || /Error response from daemon/.test(c.result)) continue
    for (const { seg } of parsed(c).filter(s => s.sure)) {
      const { cmd, args } = command(seg)
      const sub = args[0] === 'image' || args[0] === 'container' || args[0] === 'buildx' ? args[1] : args[0]
      if (cmd !== 'docker' || !verbs.includes(sub)) continue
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
    const folders = [r.repo, ...r.worktrees.map(w => w.path)].map(p => real(p))
    for (const w of r.worktrees) w.own = sessionFolder(sessions, w.path) ?? pathRecord(calls, w.path, birth(w.path))
    for (const b of r.branches) b.own = branchRecord(calls, b.name, folders, branchCreated(r.repo, b.name))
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
