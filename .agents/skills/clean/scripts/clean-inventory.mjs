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

function real(path) {
  try { return realpathSync(path) } catch { return path }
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
  /<<<|<<(?<tabs>-?)(?:[ \t]|\\\n)*(?<document>(?:\\[\s\S]|'[^']*'|"[^"]*"|[^\s;&|<>()'"\\])+)/, /&&|\|\||>&/,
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

// Text that can open an arithmetic, a subscript or an expansion, in which a # and a << are operators, or a ` `, which
// ends a comment; and a part of the text that is closed again: from its bracket or quote to the next one, which has
// to be its end. A bracket that no CLOSED takes stays open, also when a shell reads it as text.
const OPEN = /\(\(|\[|`|\$\{/
const CLOSED = new RegExp(['"X"', "'X'", '\\[X\\]', '\\$\\{X\\}', '\\(\\(X\\)\\)'].join('|').replaceAll('X', '[^\'"`\\\\()[\\]{}]*'), 'g')
// The text of a here-document from the first $(( )), ${ } or subscript on. A ${name} only reads the variable.
const EXPRESSION = /\$(?:\(\(|\{(?!\w+\})|[^\s(]*\[)[^]*/

// The commands (segments) of a call's shell text, read once from left to right. Comments, here-documents, the
// backslash and newline that join two lines, and the words that open, divide or close a block are left out. A
// here-document without an end takes the rest of the text, and a segment << stands for it, because the << of
// arithmetic is read as such a document and hides commands that ran. The property evaluated of the list of segments
// is the part of the text left out that a shell may evaluate, which places() needs. All of it counts, except where
// it is certain that no shell evaluates it:
// - a comment behind a blank or an operator, when nothing before it is OPEN;
// - the body of a here-document, when nothing before its << is OPEN and it stands in no $( ), whose output can be
//   evaluated and whose ) can end it. When no part of its word is quoted, its text still counts from the first
//   expression in it on.
// Each segment has seg, its text; bare, the same without its quoted text; open, the blocks and quotes it stands in;
// apart, whether a pipe or an & runs it in a process of its own; and sure, whether it ran when the call
// succeeded: not after a ||, which runs only when its left side failed, not after a segment that ends its
// shell, not after a !, not inside a condition, a loop or a function body, and after a && only
// when a skip would have failed the call.
function segments(input) {
  const segs = Object.assign([], { evaluated: '' })
  let kept = '' // the text read so far, without what is left out and with an _ for each part that is CLOSED
  const count = text => { segs.evaluated += text.replaceAll('\\\n', '') + '\n' }
  const inExpression = () => {
    for (let before; before !== kept;) kept = (before = kept).replace(CLOSED, '_')
    return OPEN.test(kept)
  }
  const open = [{ list: 0 }] // list: the index of the first segment of the current list of && and ||
  const documents = []
  let seg = null
  let op = { token: '' }
  let skipped = false
  let negated = false
  let body = false // whether the next { or ( opens a function body
  const top = () => open.at(-1)
  const maybe = () => skipped || negated || Boolean(top().maybe)
  const add = (text, bare = text) => {
    if (!seg) segs.push(seg = { seg: '', bare: '', open: [...open], op, apart: op.token === '|', chained: top().chained, maybe: maybe() })
    seg.seg += text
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
  for (let at = 0; at < input.length;) {
    const inQuote = top().end === '"'
    const tokens = inQuote ? QUOTED_TOKEN : TOKEN
    tokens.lastIndex = at
    const { 0: token, groups = {} } = tokens.exec(input)
    at = tokens.lastIndex
    // In an expression a \ at the end of the comment joins the next line to it.
    if (groups.comment && (!/(?:^|[\s;&|])$/.test(kept) || inExpression())) count(/(?:\\\n|[^\n])*/.exec(input.slice(at - token.length))[0])
    if (token === '\\\n' || groups.comment) continue
    const counts = groups.document && (inExpression() || open.some(b => b.substitution))
    kept += token
    if (token === '"' || token === '`') {
      const closes = top().end === token
      if (closes) open.pop()
      add(token, QUOTE)
      if (!closes) enter(token, { substitution: token === '`' })
    } else if (token === '$(') { add(token); enter(')', { substitution: true }) }
    else if (inQuote) add(token)
    else if (groups.quoted) add(token, QUOTE)
    else if (token === "'") enter(token, { substitution: true })
    else if (groups.document) {
      count(token)
      documents.push({ ...groups, counts })
    }
    else if (token === '\n') {
      for (const d of documents.splice(0)) {
        const start = at
        at = documentEnd(input, at, d)
        const body = input.slice(start, at === -1 ? undefined : at)
        if (d.counts) count(body)
        else if (!QUOTED.test(joined(d.document))) count(EXPRESSION.exec(body.replaceAll('\\\n', ''))?.[0] ?? '')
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

// The word of a here-document without the joined lines, which a shell keeps in single quotes.
const joined = document => document.replace(/('[^']*')|\\\n/g, '$1')
const QUOTED = /[\\'"]/

// Where the last line of a here-document's body ends, or -1 when it has none, as when its word has two lines. When
// no part of the document's word is quoted, a backslash joins two lines of the body too.
function documentEnd(input, at, { tabs, document }) {
  const whole = joined(document)
  const word = whole.replace(/'([^']*)'|"([^"]*)"|\\(.)/g, (_, single, double, escaped) => single ?? double?.replace(/\\([$`"\\])/g, '$1') ?? escaped)
  if (word.includes('\n')) return -1
  const unjoined = QUOTED.test(whole) ? '' : '(?<!(?<!\\\\)(?:\\\\\\\\)*\\\\\\n)'
  const end = new RegExp(`(?<=\\n)${unjoined}${tabs ? '\\t*' : ''}${escape(word)}(?=\\n|$)`, 'g')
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
// The words of a shell segment, with quotes removed; a word can join quoted and bare parts ('/a b'/x). A word with
// the start of a $( ) or ` ` goes on to its end, because what stands in there are the words of another command. A
// quote is open at the end of a segment when a $( ) in it holds more than one command.
function words(seg) {
  const found = []
  const number = (text, mark) => text.split(mark).length - 1
  const goesOn = w => (w.includes('$(') && number(w, '(') > number(w, ')')) || number(w, '`') % 2 === 1
  for (const w of seg.match(/(?:\\[\s\S]|'[^']*'|"(?:\\[\s\S]|[^"\\])*"?|\\$|[^\s'"\\])+/g) ?? []) {
    if (found.length && goesOn(found.at(-1))) found[found.length - 1] += ' ' + w
    else found.push(w)
  }
  return found.map(w => w.replace(/'([^']*)'|"([^"]*)"/g, (_, a, b) => a ?? b))
}
const norm = path => join(real(dirname(path)), basename(path))
// A path with a variable or the output of a command in it is unknown, and so is one with a backslash or a {, which
// a shell reads, and one that begins with a ~, because locate() has already replaced each ~ that a shell expands.
const absolute = (p, dir) => (typeof p !== 'string' || !p || /^~|[$`\\{]/.test(p) ? null : p.startsWith('/') ? p : dir ? resolve(dir, p) : null)

const PREFIXES = ['sudo', 'env', 'command', 'time', 'nohup', 'exec']

// The command a segment runs, with its arguments: the first word after variable assignments
// and prefixes such as sudo or env. A word later in the segment (echo mkdir x) is no command.
// A segment that only stores an output, name=$(command), runs that command, and storedIn is the name.
function command(seg) {
  const [, storedIn = null, , inner] = /^\s*(\w+)=("?)\$\(([^()]*)\)\2\s*$/.exec(seg) ?? []
  const w = words(inner ?? seg)
  let k = 0
  while (k < w.length && (/^\w+=(?!.*(?:\$\(|`))/.test(w[k]) || PREFIXES.includes(w[k]))) k++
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
  else if (target) found.push(...pos.map(p => absolute(join(target, basename(p)), dir)))
  else if (pos.length >= 2) {
    const d = pos.at(-1)
    found.push(absolute(d, dir), ...pos.slice(0, -1).map(p => absolute(join(d, basename(p)), dir)))
  }
  return found.filter(Boolean)
}

// A text that every shell reads as itself, also without quotes around it.
const PLAIN = /^[\p{L}\p{M}\p{N}_/.,:@%+-]*$/u

// The commands that read further commands, which can set any variable and hold a cd, and those that change the folder.
// A cd right behind a $( or ` changes only the folder in there. TEXT_LOADS finds the first ones, and a . that a word
// follows, in a text of which it is not known where a command starts.
const LOADS = /(?<![\w./:@%+,-])(?:eval|source)(?![\w./:=@%+,-])/g
const MOVES = /(?<![\w./:@%+,-]|[(`]\s*)(?:cd|chdir|pushd|popd)(?![\w./:=@%+,-])/g
const TEXT_LOADS = new RegExp(`${LOADS.source}|(?<![^\\s;&|('"])\\.\\s+["'$~./\\w]`)

// The name of the command that a text starts with, behind assignments, options, numbers and the commands that run
// one of their words in the same shell or as a program; empty when there is none.
const RUNNERS = [...PREFIXES, 'builtin', 'nocorrect', 'noglob', 'repeat']
const started = text => words(text).find(w => !/^(?:\w+=|-|\d+$)/.test(w) && !RUNNERS.includes(w)) ?? ''
const isPlainName = name => /^\\?(?:\[\[?|[\w./:+-]+)$/.test(name)
// The commands that keep or run a text of commands in the same shell.
const takesCommands = name => /^\\?(?:alias|emulate|mapfile|readarray|trap)$/.test(name)

// A segment, and what stands in it behind each $( and `, where another command starts.
const starts = seg => [seg, ...seg.split(/\$\(|`/).slice(1)]

// Whether a command of LOADS or MOVES can run in a segment. Each of these words counts, except where it is certain
// that it is only an argument: a command with a plain name stands before it, with no bracket between them, that takes
// no commands, and the call has no command that can run a word given to it: no function and no name of a command that
// is not plain, such as $x or "$@".
function canRun(c, seg, names) {
  c.indirect ??= parsed(c).some(s => /\(\s*\)|^\s*function\b/.test(s.bare) || starts(s.seg).map(started).some(name => name && !isPlainName(name)))
  return [...seg.matchAll(names)].some(({ index }) => {
    const before = seg.slice(0, index).split(/\$\(|`/).at(-1)
    return c.indirect || !isPlainName(started(before)) || takesCommands(started(before)) || /[(){}\]]/.test(before)
  })
}

// Whether a segment can read further commands. A . counts only as the name of a command, because it is mostly a folder.
const loads = (c, seg) => canRun(c, seg, LOADS) || starts(seg).some(text => /^\\?\.$/.test(started(text)) || (takesCommands(started(text)) && TEXT_LOADS.test(text)))

// The text of a segment with its variables replaced by their values, and home in the place of each ~ that a shell
// expands: one at the start of a word or of an assigned value, right before a / or the end of the word. What stands
// behind a backslash stays. So do a $name with a ' on both sides and a ~ with a ' or a " on both sides, because they
// can stand in quotes, and a $name right before a [ or a : (a subscript or a modifier for zsh) or a letter outside
// ASCII (a part of the name for zsh). What stays is unknown.
function fill(text, variables, home) {
  return text.replace(/\\[\s\S]|(?<=^(?:\w+=)?|[\s<>])~(?=[/\s]|$)|\$(?:(\w+)(?![\w[:\u0080-\uffff])|\{(\w+)\})/g, (whole, name, braced, at) => {
    const quote = whole === '~' ? /['"]/ : /'/
    if (quote.test(text.slice(0, at)) && quote.test(text.slice(at))) return whole
    return whole === '~' ? home : variables.get(name ?? braced) ?? whole
  })
}

// Each segment of a shell call that surely ran, with the folder it runs in: the transcript row's working
// folder, changed by a cd in an earlier segment of the same call. The folder is unknown after a cd that may
// not have run, after one that is not the first word of its segment (a builtin before it aside) or is a chdir, because
// not every shell runs it, after a cd with an option or with a part of a path in a call that names CDPATH, after a
// segment that can read further commands, after the end of a block or a pipe with one of these in it, and inside
// $( ), where a cd can stand right behind the bracket.
// A variable is replaced by its value when an earlier segment that surely ran sets it, at the top level of the
// call and to a plain text, and setOnce() finds no second place that can set it; any other variable stays in
// the segment, and a path that contains it is no record. The same holds for a ~ in a call that can set HOME.
function* locate(c) {
  let dir = c.cwd
  let cdBlock = null
  const variables = new Map()
  const home = c.input.includes('~') && PLAIN.test(homedir()) && !places(c, 'HOME') ? homedir() : '~'
  for (const s of parsed(c)) {
    if (cdBlock && !s.open.includes(cdBlock)) dir = null
    const seg = fill(s.seg, variables, home)
    const [, name, value] = /^(\w+)=(?!\s+\S)(.*)$/s.exec(seg) ?? []
    if (name && s.sure && atTopLevel(s) && setOnce(c, name)) {
      const parts = words(value)
      if (parts.length === 1 && PLAIN.test(parts[0])) variables.set(name, parts[0])
    }
    if (canRun(c, seg, MOVES) || loads(c, seg)) {
      const [, rest = ''] = /^\s*(?:builtin\s+)?\\?(?:cd|pushd)\s(.*)$/s.exec(seg) ?? []
      const to = words(rest).find(word => !/^\d?>/.test(word)) ?? ''
      const known = s.sure && !s.apart && (to.startsWith('/') || (!/^[-+]/.test(to) && !/\bcdpath\b/i.test(c.input)))
      dir = known ? absolute(to, dir) : null
      cdBlock = s.open.at(-1)
    } else if (s.sure) yield { ...s, seg, bare: fill(s.bare, variables, home), dir: substituted(s) ? null : dir }
  }
}

// The variables that a shell sets or changes by itself, that it reads to split or find something, or that are tied
// to another name, such as path and PATH in zsh: the names in the manuals of bash 5.3 and zsh 5.9, those both shells
// list when they are asked, and whole families of names where that is shorter. Digits name the arguments of the call.
// An assignment does not tell the value of any of them.
const SHELL_VARIABLE = new RegExp(`^(?:${[
  /\d\w*|_|\w+_PID|(?:BASH|COMP|DIRSTACK|EPOCH|HIST|HOST|PROMPT|READLINE|TRY_BLOCK|ZLE|ZSH|dis_|zcurses|zle_|zsh_)\w*/,
  /ARGC|BAUD|CDPATH|COLUMNS|COPROC|CPUTYPE|EGID|ERRNO|EUID|FIGNORE|FPATH|FUNCNAME|FUNCNEST|GID|GLOBSORT|GROUPS|HOME|IFS|KEYBOARD_HACK|KEYTIMEOUT/,
  /LINENO|LINES|LISTMAX|LOGCHECK|LOGNAME|MACHTYPE|MAILCHECK|MAILPATH|MANPATH|MAPFILE|MATCH|MBEGIN|MEND|MODULE_PATH|NULLCMD|OLDPWD|OPTARG|OPTERR/,
  /OPTIND|OSTYPE|PATH|PIPESTATUS|PPID|PS\d|PSVAR|PWD|RANDOM|READNULLCMD|REPLY|RPROMPT\d*|RPS\d|SAVEHIST|SECONDS|SHELL|SHELLOPTS|SHLVL|SPROMPT/,
  /SRANDOM|TERM|TIMEFMT|TMOUT|TMPPREFIX|TTY|TTYIDLE|UID|USERNAME|VENDOR|WATCH|WATCHFMT|WORDCHARS|ZPCRE_OP|aliases|argv|builtins|cdpath|commands/,
  /dirstack|epochtime|errnos|fignore|fpath|funcfiletrace|funcsourcetrace|funcstack|functions|functions_source|functrace|galiases|histchars|history/,
  /historywords|jobdirs|jobstates|jobtexts|keymaps|langinfo|mailpath|manpath|mapfile|match|mbegin|mend|module_path|modules|nameddirs|options/,
  /parameters|patchars|path|pipestatus|prompt|psvar|reply|reswords|saliases|signals|status|sysparams|termcap|terminfo|userdirs|usergroups|watch|widgets/,
].map(r => r.source).join('|')})$`)

// Whether only one place of a call can set a variable, and the shell does not set it by itself. Whether that place
// is an assignment, and whether it ran, is for the caller to decide.
const setOnce = (c, name) => !SHELL_VARIABLE.test(name) && places(c, name) === 1

// The number of places in a call that can set a variable. A segment that can read further commands can set any
// variable, and a changed IFS can split any value: with one of them there is no limit. Not seen are a name of a
// variable or of a command that the call puts together while it runs.
function places(c, name) {
  c.unlimited ??= parsed(c).some(s => loads(c, s.seg)) || TEXT_LOADS.test(parsed(c).evaluated) || occurrences(c, 'IFS') > 0
  return c.unlimited ? Infinity : occurrences(c, name)
}

// How often a call can set a variable by its name. The name is looked for in the segments and in the part of the text
// left out that a shell may evaluate.
// Every place where the name stands as a word of its own counts, whatever the command around it is. So do
// ${name=text} and ${name:=text}, also with a subscript, and an option with the name right behind it, such as
// -vname. Any other use that begins with $name or ${name does not count.
// An IFS= in front of one command holds for that command alone and does not count.
// Two forms of a folder with that name do not count either:
// - /name/ right before a letter, a digit, an _ or a dot. In a path it is text, and in arithmetic the division
//   behind the name only reads it. These characters stand in the call exactly so: between them the segments leave
//   out only the backslash and newline that a shell leaves out too, because no / and no letter can follow a
//   comment, the word behind a << or a word that opens a block. What else can follow, such as a quote, a
//   backslash, a $ or a {, can become the = of a/name/=2, which bash 3.2, the /bin/bash of macOS, takes as an
//   assignment to the name.
// - The last folder of the name's own assignment, name=/a/name: the name= before it counts, and only a plain text is
//   taken as the value. The assignment has to begin with the name, because in ((xname=a/name a ++ on the next line
//   still changes it.
// Every other name behind a slash counts, because a/name++ changes it.
function occurrences(c, name) {
  const lastFolder = new RegExp(`^(${name}=.*/)${name}`, 's')
  const forOneCommand = seg => /^\s*IFS=/.test(seg) && isPlainName(words(seg)[1] ?? '')
  const text = [...parsed(c).map(({ seg }) => (name === 'IFS' && forOneCommand(seg) ? seg.replace(name, '') : seg.replace(lastFolder, '$1.'))), parsed(c).evaluated].join('\n')
  const word = `(?<![\\w$]|\\$\\{)(?!(?<=/)${name}/[\\w.])${name}\\b`
  return text.match(new RegExp(`${word}|(?<=\\s-\\w+)${name}\\b|\\$\\{${name}(?:\\[[^\\]]*\\])?:*=`, 'g'))?.length ?? 0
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
  const prints = (s, name) => new RegExp(`^\\s*(?:echo|printf\\s+(['"])%s\\\\n\\1)\\s+("?)\\$(?:${name}|\\{${name}\\})\\2\\s*$`).test(s.seg) && atTopLevel(s)
  return segs.filter((s, i) => {
    const { cmd, storedIn } = command(s.seg)
    if (cmd !== 'mktemp' || /(?<!2)>/.test(s.seg) || !atTopLevel(s)) return false
    return !storedIn || (setOnce(c, storedIn) && segs.slice(i + 1).some(later => prints(later, storedIn)))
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
