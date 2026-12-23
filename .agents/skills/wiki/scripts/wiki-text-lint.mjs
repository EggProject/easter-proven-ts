#!/usr/bin/env node
// wiki-text-lint: reports the marks of filler text in English wiki pages, and pages without a source.
//   filler       words and phrases that can be deleted without losing a fact.
//   inflated     words that praise or enlarge the subject instead of describing it.
//   vague        a quantity or an authority without a number or a name.
//   contrast     "not only X but Y", "it is not X, it is Y": denies what nobody claimed.
//   exclamation  an exclamation mark in prose.
//   em-dash      U+2014 in prose.
//   no-source    a page without a link to a file of the repository; pages whose name starts with _ are exempt.
// Fenced code, code spans, link targets and HTML comments are not prose and are not read.
// Usage: node scripts/wiki-text-lint.mjs <file|folder>...
// Exit: 0 clean, 1 findings, 2 usage or read error.
import { readFileSync, readdirSync, realpathSync, statSync } from 'node:fs'
import { basename, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const words = list => new RegExp(`(?<![\\w-])(?:${list.join('|')})(?![\\w-])`, 'giu')

const PROSE_RULES = [
  ['filler', words([
    'simply', 'just', 'easily', 'easy', 'quickly', 'effortless(?:ly)?', 'obviously', 'clearly', 'basically', 'actually', 'essentially',
    'very', 'really', 'quite', 'of course', 'please', 'let(?:\'|’)s', 'in order to', 'as a means to', 'at this time', 'as you can see',
    'needless to say', 'it(?:\'s| is) (?:important|worth|crucial) (?:to note|noting|to remember|mentioning)', 'note that', 'keep in mind',
    'additionally', 'moreover', 'furthermore', 'in addition', 'in summary', 'in conclusion', 'to summarize', 'overall', 'ultimately',
    'at the end of the day', 'when it comes to', 'dive in(?:to)?', 'deep dive', 'whether you(?:\'re| are)', 'i hope this helps',
  ])],
  ['inflated', words([
    'powerful', 'robust(?:ly|ness)?', 'seamless(?:ly)?', 'comprehensive(?:ly)?', 'cutting-edge', 'state-of-the-art', 'world-class', 'best-in-class',
    'game-chang(?:er|ing)', 'groundbreaking', 'revolutionary', 'innovative', 'elegant(?:ly)?', 'holistic', 'vibrant', 'rich', 'profound',
    'remarkabl[ey]', 'crucial(?:ly)?', 'pivotal', 'vital', 'essential', 'invaluable', 'valuable', 'meticulous(?:ly)?', 'intricate', 'intricacies', 'multifaceted',
    'leverag(?:e|es|ed|ing)', 'utiliz(?:e|es|ed|ing)', 'facilitat(?:e|es|ed|ing)', 'delv(?:e|es|ed|ing)', 'showcas(?:e|es|ed|ing)', 'underscor(?:e|es|ed|ing)',
    'highlight(?:s|ed|ing)?', 'emphasiz(?:e|es|ed|ing)', 'empower(?:s|ed|ing)?', 'elevat(?:e|es|ed|ing)', 'unlock(?:s|ed|ing)?', 'foster(?:s|ed|ing)?',
    'bolster(?:s|ed|ing)?', 'enhanc(?:e|es|ed|ing)', 'streamlin(?:e|es|ed|ing)', 'garner(?:s|ed|ing)?', 'boasts', 'testament', 'tapestry', 'landscape', 'journey',
    'serves as', 'stands as', 'plays a (?:\\w+ )?role',
  ])],
  ['vague', words([
    'various', 'numerous', 'a number of', 'a variety of', 'a wide range of', 'etc', 'and so on', 'and more', 'experts (?:say|argue|agree)',
    'studies show', 'it is (?:widely|generally|commonly) (?:known|accepted|believed)', 'best practices?', 'industry[- ]standard',
  ])],
  ['contrast', /(?<![\w-])not (?:only|just|merely)(?![\w-])|(?<![\w-])it(?:'s|’s| is) not [^.;:!?]{1,60}[,;] it(?:'s|’s| is)(?![\w-])/giu],
  ['exclamation', /!(?=\s|$)/gu],
  ['em-dash', /\u2014/gu],
]
const REPOSITORY_FILE = /\]\(https:\/\/github\.com\/[^/\s)]+\/[^/\s)]+\/(?:blob|tree)\/[^\s)]+\)/u
const FENCE = /^\s*(?:> ?)?(`{3,}|~{3,})/u
const blank = text => text.replaceAll(/[^\n]/gu, ' ')

// The text with everything that is not prose replaced by spaces, so that lines and columns stay.
export function prose(text) {
  let fence = ''
  const lines = text.split('\n').map(line => {
    const mark = FENCE.exec(line)?.[1] ?? ''
    if (fence === '' && mark === '') return line
    if (fence === '') fence = mark
    else if (mark.startsWith(fence) && line.trim() === mark) fence = ''
    return blank(line)
  })
  return lines.join('\n')
    .replaceAll(/<!--[\s\S]*?-->/gu, blank)
    .replaceAll(/(?<!`)(`+)(?!`)[\s\S]*?(?<!`)\1(?!`)/gu, blank)
    .replaceAll(/\]\([^)\s]*\)/gu, blank)
    .replaceAll(/<?https?:\/\/\S+/gu, blank)
}

// The findings of one page, in the order of the text.
export function lintPage(name, text) {
  const readable = prose(text)
  const found = PROSE_RULES.flatMap(([rule, pattern]) => [...readable.matchAll(pattern)].map(match => {
    const before = readable.slice(0, match.index).split('\n')
    return { column: before.at(-1).length + 1, line: before.length, rule, text: match[0] }
  })).toSorted((first, second) => first.line - second.line || first.column - second.column)
  if (!name.startsWith('_') && !REPOSITORY_FILE.test(text)) {
    found.push({ column: 1, line: 1, rule: 'no-source', text: 'the page links to no file of the repository' })
  }
  return found
}

const pagesOf = target => statSync(target).isDirectory()
  ? readdirSync(target, { recursive: true }).filter(name => name.endsWith('.md')).toSorted().map(name => join(target, name))
  : [target]

function main(targets) {
  if (targets.length === 0) {
    console.error('usage: node scripts/wiki-text-lint.mjs <file|folder>...')
    return 2
  }
  try {
    const pages = targets.flatMap(pagesOf)
    if (pages.length === 0) throw new Error(`no Markdown page in ${targets.join(', ')}`)
    const findings = pages.flatMap(page => lintPage(basename(page), readFileSync(page, 'utf8')).map(finding => ({ page, ...finding })))
    for (const { column, line, page, rule, text } of findings) console.log(`${page}:${line}:${column} ${rule}: ${text}`)
    console.log(`${pages.length} pages, ${findings.length} findings`)
    return findings.length === 0 ? 0 : 1
  } catch (error) {
    console.error(String(error))
    return 2
  }
}

if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) process.exitCode = main(process.argv.slice(2))
