#!/usr/bin/env node
// Records the reference answer for the Markdown block test: which lines of each
// generated document CommonMark puts in an example block (a fenced block in a
// language other than shell, or an indented code block), and the normalized labels
// of its link reference definitions (left out when there are none). The reference is the
// commonmark.js package (the CommonMark reference implementation), which the test
// itself never loads, so the test needs no network and no install.
// Usage: node record-markdown-blocks.mjs <folder that holds node_modules/commonmark>
//   Install it there first: npm install --prefix <folder> --ignore-scripts commonmark@0.31.2
// It rewrites ../fixtures/markdown-blocks/commonmark-0.31.2.json; review the diff.
import { createRequire } from 'node:module'
import { writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const [prefix] = process.argv.slice(2)
if (!prefix) {
  process.stderr.write('usage: node record-markdown-blocks.mjs <folder that holds node_modules/commonmark>\n')
  process.exit(2)
}
const { Parser } = createRequire(join(prefix, 'node_modules', 'x.js'))('commonmark')
const SHELL = new Set(['', 'bash', 'sh', 'shell', 'zsh', 'console'])
// Line forms that exercise every block kind the reader follows: containers, list
// items, setext underlines, link reference definitions, fences, indented code and
// HTML blocks, also the forms that are almost one of these (a tab, an escape or junk
// in a definition, a backtick in a backtick fence's info string, a tag whose name
// starts like a kind 1 name), and forms with a CR line ending inside. The recording holds every two-line document and random
// longer ones.
const FORMS = ['text', 'text b', '', '>', '> ', '> text', '>     code', '> >     code', '    code', '      code', '\tcode', '- text', '-     code', '- ', '-', '1. text', '2. text', '  text', '  continued', '   text',
  '===', '=', '---', '--', '* * *', '# h', '```', '```sh', '```dockerfile', '~~~', '~~~js', '[q]: /x.md', '[q]:', '/x.md', '"title"', '[q]: /x.md "t"', '<div>', '</div>', '<!--', '-->', '<my-tag>', '> ===', '> [q]: /x.md', '  ===', '- > text', '> - text', '>\t', '\t\tcode', '    > text',
  '> - ```dockerfile', '  > ```', '1. >     code', '   - text', '      - text', '> > text', '<pre>', '</pre>', '<?x', '?>', '  [q]: /y', '  "t"', '***', '___', '+ text', '10) text', '\t- text', '-\ttext',
  '[q]:\t/x.md', '[q]: /x.md\t', '[q]:\t', '\t/x.md', '[a]: /x "t\\"x"', "[a]: /x 't\\'x'", '[a]: /x (t\\)x)', '[a]: <x\\>y>', '[a]: /x(y', '[a]: /x(y)',
  '[q]: /x.md junk', '[q]: /x.md "unterminated', '[q]: /x.md "t" junk', "'t'", '(t)', '"t" junk', '[q]: <>', '[q]: <a b>', '[]: /x', '[^1]: /x', '[q]:/x', '[a\\]]: /x',
  '[q]: /x "t"\t', '```js `', '> ```js `', '>\t    code', '<pre/>', '<script-src>', '<SCRIPT/>', '<pre-foo>', '<textarea/>',
  'text\r===', '[q]: /x.md\rtext', '```js\r/x.md', '> text\r>     code']
let seed = 20261119
const random = () => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed / 2147483648 }
const reference = (text) => {
  const examples = new Set()
  const parser = new Parser()
  const walker = parser.parse(text).walker()
  for (let event = walker.next(); event; event = walker.next()) {
    const node = event.node
    if (!event.entering || node.type !== 'code_block') continue
    if (node._isFenced && SHELL.has((node.info ?? '').trim().split(/\s/)[0].toLowerCase())) continue
    const first = node.sourcepos[0][0] - 1 + (node._isFenced ? 1 : 0)
    const count = node.literal.split('\n').length - 1
    for (let line = first; line < first + count; line++) examples.add(line)
  }
  const labels = Object.keys(parser.refmap).sort()
  return { examples: [...examples].sort((a, b) => a - b), ...(labels.length > 0 ? { labels } : {}) }
}
const documents = []
for (const first of FORMS) for (const second of FORMS) documents.push(`${first}\n${second}\n`)
for (let d = 0; d < 2000; d++) {
  const lines = []
  const count = 3 + Math.floor(random() * 8)
  for (let i = 0; i < count; i++) lines.push(FORMS[Math.floor(random() * FORMS.length)])
  documents.push(`${lines.join('\n')}\n`)
}
const recorded = documents.map((text) => ({ text, ...reference(text) }))
const out = fileURLToPath(new URL('../fixtures/markdown-blocks/commonmark-0.31.2.json', import.meta.url))
writeFileSync(out, `${JSON.stringify(recorded)}\n`)
process.stdout.write(`recorded ${recorded.length} documents into ${out}\n`)
