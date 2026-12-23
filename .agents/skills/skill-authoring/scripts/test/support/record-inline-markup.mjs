#!/usr/bin/env node
// Records the reference answer for the Markdown inline test: in each generated document,
// the line and column of every *, _ and ~ that opens or closes emphasis, strong emphasis
// or strikethrough, of every backtick that is text (it opens no code span), and of the
// start of every inline link destination. The reference is micromark with GFM
// strikethrough, read as mdast with source positions. A document without ~ is kept only
// when commonmark.js (the CommonMark reference implementation) renders it the same, so
// the recording holds no case where the two differ (micromark applies the rule of 3 to
// what is left of a run, commonmark.js to the whole run). A document with ~ has single *
// and _ runs only, where that rule cannot differ. A document where the rule reads path
// syntax first (src/**/x, ~/x) is left out. The test itself never loads these
// packages, so it needs no network and no install.
// Usage: node record-inline-markup.mjs <folder that holds node_modules>
//   Install them there first: npm install --prefix <folder> --ignore-scripts
//   commonmark@0.31.2 micromark@4.0.3 micromark-extension-gfm-strikethrough@2.1.0
//   mdast-util-from-markdown@2.1.0 mdast-util-gfm-strikethrough@2.0.1
// It rewrites ../fixtures/markdown-inline/micromark-4.0.3.json; review the diff.
import { createRequire } from 'node:module'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const [prefix] = process.argv.slice(2)
if (!prefix) {
  process.stderr.write('usage: node record-inline-markup.mjs <folder that holds node_modules>\n')
  process.exit(2)
}
// These packages are ES modules whose entry point is index.js.
const load = (name) => import(pathToFileURL(join(prefix, 'node_modules', name, 'index.js')).href)
const { fromMarkdown } = await load('mdast-util-from-markdown')
const { micromark } = await load('micromark')
const { gfmStrikethrough } = await load('micromark-extension-gfm-strikethrough')
const { gfmStrikethroughFromMarkdown } = await load('mdast-util-gfm-strikethrough')
const { Parser, HtmlRenderer } = createRequire(join(prefix, 'node_modules', 'x.js'))('commonmark')

// Inline forms around emphasis, strikethrough, code spans, escapes, autolinks, raw HTML
// and links, also a tab and an ATX closing run, in paragraphs (one may start with a
// definition or end in a setext underline) and headings inside blockquotes and list items.
const COMMON = ['a', ' ', ' ', '(', ')', '.', ':', '`', '``', '\\*', '\\_', '\\~', '\\`', '[', ']', '](x)', '](<y>)', '](/z.md)', '][q]', '<b>', '</b>', '<ab:c>', 'é', '😀', '/x.md', '\t', ' #', ' ##']
const WITHOUT_TILDE = [...COMMON, '*', '**', '***', '****', '_', '__', '___', '*_', '_*']
const WITH_TILDE = [...COMMON, '*', '_', '*', '_', '~', '~', '~', '~~', '~~', '~~', '~~~']
const PREFIX = ['', '', '', '# ', '> ', '- ', '1. ', '  ', '> > ']
let seed = 20261119
const random = () => {
  seed = (seed + 0x6d2b79f5) | 0
  let t = Math.imul(seed ^ (seed >>> 15), 1 | seed)
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296
}
const pick = (list) => list[Math.floor(random() * list.length)]
const generate = (forms) => {
  const lines = []
  const count = 1 + Math.floor(random() * 3)
  for (let l = 0; l < count; l++) {
    const parts = ['x ']
    const n = 1 + Math.floor(random() * 9)
    for (let i = 0; i < n; i++) parts.push(pick(forms))
    lines.push(pick(PREFIX) + parts.join('').replace(/ +$/, ''))
  }
  // A paragraph may start with a definition or turn into a setext heading.
  const shape = random()
  const body = shape < 0.1 ? `[d]: /d.md\n${lines.join('\n')}` : shape < 0.2 ? `${lines.join('\n')}\n===` : lines.join('\n')
  return `[q]: /defined\n\n${body}\n`
}
const html = (text) => [micromark(text, { allowDangerousHtml: true }), new HtmlRenderer().render(new Parser().parse(text))].map((h) => h.replace(/ href="[^"]*"/g, '').replace(/\n/g, '').replace(/ \/>/g, '>'))

const reference = (text) => {
  const lineStarts = [0]
  for (let i = 0; i < text.length; i++) if (text[i] === '\n') lineStarts.push(i + 1)
  const at = (offset) => {
    let line = 0
    while (line + 1 < lineStarts.length && lineStarts[line + 1] <= offset) line += 1
    return [line, offset - lineStarts[line]]
  }
  const markup = []
  const links = []
  const walk = (node) => {
    const start = node.position?.start.offset
    const end = node.position?.end.offset
    if (node.type === 'emphasis' || node.type === 'strong' || node.type === 'delete') {
      const inner = [node.children[0].position.start.offset, node.children.at(-1).position.end.offset]
      for (let o = start; o < end; o++) if (o < inner[0] || o >= inner[1]) markup.push(at(o))
    }
    if (node.type === 'text') for (let o = start; o < end; o++) if (text[o] === '`') markup.push(at(o))
    if (node.type === 'link' && text[start] === '[') {
      let pos = node.children.length > 0 ? node.children.at(-1).position.end.offset : start + 1
      while (text[pos] !== ']') pos += 1
      pos += 2
      while (text[pos] === ' ') pos += 1
      if (text[pos] === '\n') pos += 1
      while (text[pos] === ' ') pos += 1
      if (text[pos] === '<') pos += 1
      links.push(at(pos))
    }
    for (const child of node.children ?? []) walk(child)
  }
  walk(fromMarkdown(text, { extensions: [gfmStrikethrough()], mdastExtensions: [gfmStrikethroughFromMarkdown()] }))
  const sort = (list) => list.sort((a, b) => a[0] - b[0] || a[1] - b[1])
  return { markup: sort(markup), links: sort(links) }
}

const recorded = []
for (const [forms, count] of [[WITHOUT_TILDE, 1500], [WITH_TILDE, 1500]]) {
  let kept = 0
  while (kept < count) {
    const text = generate(forms)
    if (forms === WITHOUT_TILDE) {
      const [a, b] = html(text)
      if (a !== b) continue
      // Two adjacent single forms make a longer run.
    } else if (/(?<!\\)\*\*|(?<!\\)__/.test(text)) continue
    // The rule reads path syntax first (a * or _ run after a /, a single ~ that starts a
    // word before a /), where micromark reads markup, so such a document is left out.
    if (/\/[*_]|(?<![\p{L}\p{M}\p{N}_./$\\~-])~(?!~)\//u.test(text)) continue
    recorded.push({ text, ...reference(text) })
    kept += 1
  }
}
const out = fileURLToPath(new URL('../fixtures/markdown-inline/micromark-4.0.3.json', import.meta.url))
writeFileSync(out, `${JSON.stringify(recorded, null, 0).replace(/\},\{"text"/g, '},\n{"text"')}\n`)
process.stdout.write(`recorded ${recorded.length} documents into ${out}\n`)
