#!/usr/bin/env node
// text-lint: reports punctuation in prose and unfilled placeholders in text.
//   em-dash             U+2014 anywhere outside code.
//   spaced-en-dash      U+2013 with whitespace on both sides; ranges are allowed.
//   double-hyphen-dash  Exactly two hyphens adjacent to a word, or separated
//                       from a word by whitespace. Longer hyphen runs are allowed.
//                       HTML comment delimiters are syntax, not prose dashes.
//   placeholder         Every {{ anywhere, closed or not, only with --no-placeholders.
//                       Two openers are taken for code and not reported, closed or
//                       not: ${{ (an expression of GitHub Actions), and {{ before a
//                       field of a Go template ({{.Name, {{ .Name or {{- .Name).
// Fenced blocks (backticks or tildes) and matching backtick code spans are
// masked without changing offsets. Table cells remain prose.
// The address of a link is no prose: a dash in the destination of an inline link, an
// image or a link reference definition, or in an automatic link (<https://...>), is not
// reported. skill-lint.mjs reads the links as CommonMark does, so text that only looks
// like a link stays prose, and so do the text and the title of a link, a footnote, a
// bare web address and an address in raw HTML. A placeholder in an address is reported.
// Two rare forms are read in another way than on GitHub: a dash in an address after a tab,
// as in [a](<tab>b--c), is reported, and a dash in brackets that span two cells of a
// table, as in | [a | b](c--d) |, is not.
// Usage: node scripts/text-lint.mjs <file|dir>... [--no-placeholders] [--json] [--ext md,txt]
// Directories skip dot-folders, node_modules and test/fixtures (test data);
// symlinks are followed once.
// Explicit files are
// checked regardless of extension. Exit: 0 clean, 1 findings, 2 usage/read error.
import { realpathSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { basename, dirname, extname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { readMarkdown } from './skill-lint.mjs'

const USAGE = 'usage: node scripts/text-lint.mjs <file|dir>... [--no-placeholders] [--json] [--ext md,txt] [--help]\n'
const MASK = '\0'

export function proseOnly(text) {
  const chars = text.split('')
  const hide = (start, end) => {
    for (let i = start; i < end; i++) if (!/[\r\n]/.test(chars[i])) chars[i] = MASK
  }
  let fence = null
  let containers = []
  let offset = 0
  for (const line of text.split('\n')) {
    let column = 0
    let content = line.replace(/\t/g, (tab, index) => {
      const width = 4 - (index + column) % 4
      column += width - 1
      return ' '.repeat(width)
    })
    let depth = 0
    for (const container of containers) {
      const prefix = container === 'quote'
        ? content.match(/^ {0,3}> ?/)
        : content.match(new RegExp(`^ {${container}}`))
      if (!prefix && container !== 'quote' && /^\s*$/.test(content)) {
        depth++
        continue
      }
      if (!prefix) break
      content = content.slice(prefix[0].length)
      depth++
    }
    if (depth < containers.length) {
      containers = containers.slice(0, depth)
      fence = null
    }
    if (!fence) {
      while (true) {
        const quote = content.match(/^ {0,3}> ?/)
        const list = content.match(/^( {0,3})(?:[-+*]|\d{1,9}[.)])( +|$)/)
        if (quote) {
          containers.push('quote')
          content = content.slice(quote[0].length)
        } else if (list) {
          const width = list[0].length - list[2].length + (list[2].length > 4 ? 1 : list[2].length || 1)
          containers.push(width)
          content = content.slice(width)
        } else break
      }
    }
    const opening = content.match(/^ {0,3}(`{3,}|~{3,})(.*)$/)
    if (fence) {
      hide(offset, offset + line.length)
      const closing = content.match(/^ {0,3}(`{3,}|~{3,})[ \t\r]*$/)
      if (closing && closing[1][0] === fence[0] && closing[1].length >= fence.length) fence = null
    } else if (opening && (opening[1][0] !== '`' || !opening[2].includes('`'))) {
      fence = opening[1]
      hide(offset, offset + line.length)
    }
    offset += line.length + 1
  }
  const fenced = chars.join('')
  for (let i = 0; i < fenced.length;) {
    if (fenced[i] !== '`') { i++; continue }
    let slashes = 0
    for (let j = i - 1; j >= 0 && fenced[j] === '\\'; j--) slashes++
    let end = i + 1
    while (fenced[end] === '`') end++
    if (slashes % 2) { i = end; continue }
    const delimiter = fenced.slice(i, end)
    let close = end
    let found = false
    while (close < fenced.length) {
      if (fenced[close] === MASK) break
      if (fenced[close] !== '`') { close++; continue }
      let runEnd = close + 1
      while (fenced[runEnd] === '`') runEnd++
      if (runEnd - close === delimiter.length) {
        hide(i, runEnd)
        i = runEnd
        found = true
        break
      }
      close = runEnd
    }
    if (!found) i = end
  }
  return chars.join('')
}

/** Where each address of a link starts and ends in the text, in the order of the text. */
function addressRanges(text) {
  const { definitions, links, autolinks } = readMarkdown(text)
  const lineStarts = [0]
  for (const lineEnd of text.matchAll(/\r\n|\n|\r/g)) lineStarts.push(lineEnd.index + lineEnd[0].length)
  // GitHub shows a footnote ([^1]: ...) as prose, where CommonMark reads a definition.
  return [...definitions.filter(({ label }) => !label.startsWith('[^')), ...links, ...autolinks]
    .map(({ line, column, destination }) => ({ start: lineStarts[line] + column, end: lineStarts[line] + column + destination.length }))
    .sort((a, b) => a.start - b.start)
}

/** The findings, in the order of the text, that stand outside every address. */
function outsideAddresses(findings, text) {
  // The Markdown is read only for a text with a finding, because most texts have none.
  if (findings.length === 0) return findings
  const addresses = addressRanges(text)
  let next = 0
  return findings.filter(({ index }) => {
    while (next < addresses.length && addresses[next].end <= index) next++
    return next === addresses.length || index < addresses[next].start
  })
}

export function lintText(text, file, noPlaceholders = false) {
  const prose = proseOnly(text)
  let matches = []
  const add = (index, rule, message) => matches.push({ index, rule, message })
  for (const m of prose.matchAll(/\u2014/g)) add(m.index, 'em-dash', 'Replace the em dash with punctuation or a new sentence')
  for (const m of prose.matchAll(/(?<=\s)\u2013(?=\s)/g)) add(m.index, 'spaced-en-dash', 'Replace the spaced en dash with punctuation or a new sentence')
  for (const m of prose.matchAll(/(?<!-|<!)--(?![->])(?:(?<=[\p{L}\p{N}_]\s*--)|(?=\s*[\p{L}\p{N}_]))/gu)) add(m.index, 'double-hyphen-dash', 'Replace the double hyphen used at a word boundary')
  const inOrder = (a, b) => a.index - b.index
  matches = outsideAddresses(matches.sort(inOrder), text)
  if (noPlaceholders) {
    for (const m of text.matchAll(/(?<!\$)\{\{(?!(?:-\s)?\s*\.[\p{L}_])/gu)) add(m.index, 'placeholder', 'Fill or remove the template placeholder')
  }
  // Each finding is located from the one before it, so that many findings do not read the text again.
  let line = 1
  let col = 1
  let position = 0
  return matches.sort(inOrder).map(({ index, rule, message }) => {
    const lines = text.slice(position, index).split('\n')
    if (lines.length > 1) col = 1
    line += lines.length - 1
    col += [...lines.at(-1)].length
    position = index
    return { file, line, col, rule, message }
  })
}

const isTestFixtures = (path) => basename(path) === 'fixtures' && basename(dirname(path)) === 'test'

function collectFiles(targets, extensions) {
  const files = new Set()
  const visited = new Set()
  const walk = (path, explicit = false) => {
    const stat = statSync(path)
    if (!explicit && (basename(path) === 'node_modules' || (stat.isDirectory() && (basename(path).startsWith('.') || isTestFixtures(path))))) return
    const real = realpathSync(path)
    if (visited.has(real)) return
    if (stat.isDirectory()) {
      visited.add(real)
      for (const entry of readdirSync(path).sort()) {
        walk(join(path, entry))
      }
    } else if (stat.isFile()) {
      if (explicit || extensions.has(extname(path).slice(1).toLowerCase())) {
        visited.add(real)
        files.add(path)
      }
    } else if (explicit) throw new Error(`not a file or directory: ${path}`)
  }
  for (const target of targets) walk(resolve(target), true)
  return [...files].sort()
}

export function main(argv) {
  if (argv.length === 1 && ['--help', '-h'].includes(argv[0])) {
    process.stdout.write(USAGE)
    return 0
  }
  const targets = []
  let asJson = false
  let noPlaceholders = false
  let extensions = new Set(['md'])
  try {
    for (let i = 0; i < argv.length; i++) {
      const arg = argv[i]
      if (arg === '--json') asJson = true
      else if (arg === '--no-placeholders') noPlaceholders = true
      else if (arg === '--ext') {
        const value = argv[++i]
        if (!value || !/^[a-z0-9]+(?:,[a-z0-9]+)*$/i.test(value)) throw new Error('--ext requires comma-separated extensions, for example md,txt')
        extensions = new Set(value.toLowerCase().split(','))
      } else if (arg.startsWith('-')) throw new Error(`unknown option: ${arg}`)
      else targets.push(arg)
    }
    if (targets.length === 0) throw new Error('at least one file or directory is required')
    const files = collectFiles(targets, extensions)
    const findings = files.flatMap((file) => lintText(readFileSync(file, 'utf8'), file, noPlaceholders))
    const report = { files_checked: files.length, findings, ok: findings.length === 0 }
    if (asJson) process.stdout.write(JSON.stringify(report, null, 2) + '\n')
    else {
      for (const f of findings) process.stdout.write(`${f.file}:${f.line}:${f.col} ${f.rule} ${f.message}\n`)
      process.stdout.write(`text-lint: ${files.length} file(s) checked, ${findings.length} finding(s)\n`)
    }
    return report.ok ? 0 : 1
  } catch (error) {
    process.stderr.write(`text-lint: ${error instanceof Error ? error.message : error}\n${USAGE}`)
    return 2
  }
}

// Compare real paths because Node resolves symlinks on import.meta.url while process.argv[1] keeps the typed path, and a path that cannot be resolved is not the entry script.
let isEntry = false
if (process.argv[1]) {
  try { isEntry = realpathSync(fileURLToPath(import.meta.url)) === realpathSync(process.argv[1]) } catch {}
}
if (isEntry) process.exitCode = main(process.argv.slice(2))
