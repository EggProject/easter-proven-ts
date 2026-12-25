#!/usr/bin/env node
// skill-lint (SKILLRULES1001): checks a skill folder, or every skill under a
// root, against Anthropic's "Skill authoring best practices"
// (https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices).
// It ONLY reports: nothing is rewritten, moved or deleted.
//
// The rules, with their rationale:
//   frontmatter-plain-scalar  strict YAML parsers reject ambiguous plain scalar
//                         values, which can make a skill disappear. Top-level
//                         same-line values containing `: ` or ` #`, or starting
//                         with a YAML indicator (including -, ? or : followed
//                         by whitespace or end of value), must be quoted or
//                         use a block scalar instead.
//   description-too-long  "Maximum 1,024 characters" (the best practices) and
//                         "Must be 1-1024 characters" (the Agent Skills
//                         specification, https://agentskills.io/specification)
//                         -> SKILL.md's description, read as YAML folds it (a
//                         plain, quoted or block scalar), may have at most 1024
//                         characters (Unicode code points). Not parsed: an
//                         anchor (&), tag (!) or alias (*), and a flow list or
//                         map ([ ], { }); such a value is counted as written.
//                         On the key line, frontmatter-plain-scalar flags it.
//                         Also not read: a quoted key or a space before the
//                         colon ("description": x, description : x) gives an
//                         empty value, a block with an explicit indentation
//                         indicator and only white-space lines is read as
//                         content, a block of only white-space lines followed
//                         by a column-0 comment line is read as content (the
//                         comment sets the indentation to 0), a block line of
//                         a space and a tab (|- then " \t") is read as empty,
//                         a surrogate pair escape (\uD83D\uDE00) stays as
//                         written, and a block map under the key is read as a
//                         plain scalar. As in YAML, only a space and a tab are
//                         white space: a no-break or other Unicode space is
//                         counted. An escape YAML does not know (\q) stays as
//                         written.
//   skill-md-too-long     "Keep SKILL.md body under 500 lines for optimal
//                         performance" -> the SKILL.md body (the text after the
//                         YAML frontmatter) may have at most 500 lines.
//   reference-missing-toc "For reference files longer than 100 lines, include a
//                         table of contents at the top" -> a references/**.md
//                         file over 100 lines needs a table of contents near its
//                         top: a heading named "Contents" / "Table of contents"
//                         / "Tartalom" / "Tartalomjegyzék" / "TOC", or at least
//                         three in-file anchor links ([..](#..)), within its
//                         first 40 lines.
//   nested-reference      "Keep references one level deep from SKILL.md" -> a
//                         file reached only THROUGH a supporting file that
//                         SKILL.md's body refers to (SKILL.md -> a.md -> b.md,
//                         and SKILL.md's body does not refer to b.md) is
//                         flagged. Files that only refer to each other off the
//                         SKILL.md path (README -> LICENSE) are not on the
//                         reading path, so they are not.
//   unlinked-helper       "Link every helper file directly from SKILL.md" -> a
//                         file in the skill folder other than SKILL.md must be
//                         the target of a markdown link [text](path) in
//                         SKILL.md's body (outside code). A backtick mention, a
//                         bare path, a link only in YAML frontmatter, or no
//                         mention at all does not count; a link to a folder
//                         does not cover the files in it. Not checked:
//                         scripts/test/fixtures/ (test data), and a file the
//                         nested-reference rule already flags.
//   missing-reference     a relative markdown link in SKILL.md's body
//                         ([text](path), outside fenced code blocks and inline
//                         code) must point to a file or folder that exists in
//                         the skill with its exact letter case (percent-encoded
//                         destinations are decoded with decodeURI; a bad escape
//                         stays as written). Only body links count: a path in
//                         backticks or YAML frontmatter is ignored, and a fenced
//                         block is usually an example.
//   instruction-file-reference  a workspace rule, not an Anthropic one: a skill
//                         stands alone and can be copied to another workspace,
//                         so no file in it (SKILL.md, references, scripts) names
//                         the workspace instruction file (INSTRUCTION_FILE_NAME),
//                         in prose or in code. The rule lives in the skill;
//                         references go from the instruction file to the skill,
//                         never back. Not checked: scripts/test/fixtures/ (test
//                         data).
//   outside-script-reference  a workspace rule, not an Anthropic one: a skill
//                         is copied as one folder, so every script it runs lives
//                         in that folder. No file in it, front matter included,
//                         names a script file (.mjs, .cjs, .js, .ts, .sh, .py,
//                         .rb, or an extensionless script under .agents/scripts/)
//                         by a path that leaves the skill: an absolute or
//                         home path outside it, a relative path whose ./ or ../
//                         segments climb out of it, or a workspace path under
//                         .agents/ or .claude/ that names an existing file of the
//                         workspace outside the skill (a missing one is taken as
//                         another repository's path). A path that leaves the
//                         skill as written but whose real folder lies in it
//                         (named through a folder link such as .claude/skills
//                         -> ../.agents/skills) stays inside. A comma, semicolon,
//                         ampersand or bar ends a path. Inside double or single
//                         quotes or a backtick span that holds a path start
//                         (backtick runs match by exact length, word-medial
//                         apostrophes neither open nor close a single-quoted
//                         outer or inner span, word-final apostrophes open no
//                         span but close an open one, and in SKILL.md front
//                         matter '' and \" escapes stay inside the span), the
//                         text is read token by token: a path starts at the
//                         first character of a token or right after any
//                         character that cannot be part of a path (not a letter,
//                         mark, digit or underscore, nor . / $ \ or -), and a //
//                         start right after such a character is a URL, not a
//                         path, a path starting with /, ~/, $HOME/, ${HOME}/, ./
//                         or ../, or a relative path (not .agents/ or .claude/)
//                         holding a ../ segment may hold spaces and runs to its
//                         first script extension (or an inner closing quote of
//                         another kind), and one right after such a character may
//                         hold spaces too, a .agents/ or .claude/ start holds no
//                         space, a token that is no
//                         script (x.md, $TOOLS/a.md, //host/a.md) ends before it,
//                         and a later path is read on its own; in prose a
//                         backtick span is a code span (backticks that open none
//                         are text). A path with * or ? is a glob, not a
//                         file, and a ?, {...} or [...] prefix right before a
//                         slash is a glob prefix with an unknown base and is
//                         skipped; a path after an environment variable other
//                         than HOME ($TOOLS/x.sh) or any complete shell
//                         expansion ($NAME, ${...}, $(...), $((...)), $N, $@,
//                         $#, $?, $!, $$, $*, $-, also closed by a quote or
//                         backtick right before the slash) has an unknown base
//                         and is skipped, whatever stands before the expansion
//                         (${HOME} and $HOME keep their home meaning when not
//                         preceded by a word or path char).
//                         Only POSIX paths are read: the workspace runs on macOS
//                         and Linux, so a Windows path (C:\x.sh, ..\x.sh) or any
//                         candidate path holding a backslash (such as a regex
//                         literal /\.js$/ or an escape) is not checked. A letter
//                         or digit of any script belongs to a path, and a line
//                         ends at an LF, a CR LF or a CR.
//                         In a Markdown file only prose, a fenced block without
//                         a language and a shell block (bash, sh, shell, zsh,
//                         console) count, also inside a blockquote; a fence
//                         whose opening line holds a path instead of a language
//                         counts as a fence without a language; a block in
//                         another language (including its opening info-string
//                         line) or an indented code block is an
//                         example of another system. The block structure follows
//                         CommonMark 0.31.2 (blockquotes, list items, lazy
//                         continuation, setext headings, link reference
//                         definitions, HTML blocks), checked against answers
//                         recorded from its reference implementation. In prose a
//                         path starts and ends at an emphasis or strikethrough
//                         delimiter, paired over the whole paragraph as
//                         CommonMark with GFM strikethrough pairs them (checked
//                         against answers recorded from micromark, agreeing with
//                         commonmark.js), so **Run**/x.sh and *_/x.sh_* count; a
//                         * or ~ that is text right before a path makes a
//                         pattern such as **/x.mjs, which is skipped. Path
//                         syntax comes first: a * or _ run right after a / is
//                         part of a glob or a name (src/**/a.mjs and
//                         lib/**/b.mjs pair as nothing), and a single ~ that
//                         starts a word before a / is a home path. In code a
//                         mark is text. Not a
//                         script path: a URL starting with // (with or without a
//                         scheme, including any path inside its query or
//                         fragment in prose, quotes or code spans), a site path
//                         (one that starts with a slash) as
//                         a Markdown link target (an inline link's destination
//                         or a reference definition's, also in angle brackets or
//                         a blockquote; not a footnote definition or a link
//                         title, which are text; a line that only looks like a
//                         definition, with text after it, a tab between its parts
//                         or right after paragraph text, is text too) or as an
//                         HTML src, href, action or poster value or a srcset URL
//                         right after the quote inside an HTML tag (a CSS url()
//                         is not one of these and is checked), and a slash path
//                         right after a placeholder such as <skill-folder>, whose
//                         base is unknown. Such a value is a URL only inside a
//                         tag opened before it and not yet closed: a tag carries
//                         to the next lines until a > or a blank line, so its
//                         src or srcset value stays a URL there and a srcset list
//                         may continue on them. Only a < that Markdown reads as
//                         raw HTML starts a tag; a quoted attribute value hides a
//                         < or a >, the open quote of the value that holds the
//                         path is allowed, and a comment, an example line, a
//                         fence, a code span or SKILL.md's front matter starts no
//                         tag. Outside a tag, in prose or in a
//                         code span, the path of such a value is checked like any
//                         other path. SKILL.md's front matter is YAML text
//                         (a leading UTF-8 BOM is ignored), never
//                         a Markdown block, so an indented line there is checked;
//                         only SKILL.md has front matter, and a leading --- block
//                         in another file is plain Markdown. A relative or home
//                         link target that leaves
//                         the skill is checked, because the link breaks when the
//                         skill is copied. After an HTML element, known by its
//                         name (including obsolete HTML elements), or
//                         self-closing, void or closed later on the
//                         line or on a continuation of the same block (where
//                         Markdown reads the closing tag as raw HTML), or after
//                         an autolink (<https://host>), a path is an ordinary
//                         path. HTML tags and plain text inside a <pre> block,
//                         and plain text inside other HTML blocks (comments,
//                         <style>), stay checked. Not checked:
//                         scripts/test/fixtures/ (test data).
//   argument-in-shell-line  Claude Code (https://code.claude.com/docs/en/skills)
//                         substitutes arguments into a !`command` line or a
//                         ```! block before the shell runs, unquoted, so an
//                         argument there is a shell injection path -> no
//                         argument placeholder ($ARGUMENTS, $ARGUMENTS[N], $
//                         and a digit, or $name for a name the `arguments`
//                         front matter key declares) inside an inline !`...`
//                         whose ! starts the line or follows white space (the
//                         only place Claude Code runs it), or inside a ```!
//                         fenced block, in SKILL.md's body.
//   unescaped-dollar-digit  "To include a literal $ before a digit ... escape
//                         it with a backslash ... Only a single backslash
//                         directly before the token escapes it" -> in a skill
//                         that takes arguments (an unescaped $ARGUMENTS or
//                         $ARGUMENTS[N] in the body, or a front matter key
//                         non-portable-argument-key flags), every $ directly
//                         followed by a digit in the SKILL.md body is
//                         preceded by exactly one backslash; otherwise a
//                         price or a shell example is replaced by an argument.
//                         The front matter is not read: Claude Code substitutes
//                         arguments only in the skill content, the Markdown
//                         after the front matter.
//   non-portable-argument-key  "If you include any field the spec doesn't
//                         allow, packaging or upload fails with a hard error
//                         ... Allowed properties are: allowed-tools,
//                         compatibility, description, license, metadata, name"
//                         (Claude Code skills docs, on claude.ai uploads and
//                         the Skills API), and of metadata: "Don't reuse
//                         frontmatter field names such as `paths` as keys"
//                         -> a top-level argument-hint or arguments front
//                         matter key, and argument-hint as a direct child of
//                         a top-level metadata: block map, are flagged: the
//                         skill writes its command form in the body next to
//                         $ARGUMENTS. A hint nested deeper or in a flow map
//                         (metadata: {argument-hint: x}), and other keys
//                         outside the spec, are not checked.
//                         The key may be plain or quoted ("argument-hint":).
//                         In argument-in-shell-line and unescaped-dollar-digit a
//                         placeholder preceded by exactly one backslash (\$1,
//                         \$ARGUMENTS) is literal text; two backslashes (\\$1)
//                         do not escape it.
//
// Usage:
//   node scripts/skill-lint.mjs <skill-dir | root-dir> [--json] [--help]
// A folder with a SKILL.md is one skill; any other folder is a root, and every
// folder under it that holds a SKILL.md is checked (node_modules and dot-folders
// are skipped). Symlinks are followed safely: every folder is visited once by
// its real path, a symlinked folder under a root is followed only when it IS a
// skill, and inside a skill only a symlink that stays inside the skill is
// entered, so a loop or a link to a big outside tree cannot multiply or stall
// the run. Exit code: 0 no finding, 1 at least one finding, 2 usage or
// read error.
import { existsSync, lstatSync, readdirSync, readFileSync, realpathSync, statSync } from 'node:fs'
import { homedir } from 'node:os'
import { basename, dirname, isAbsolute, join, normalize, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

export const DESCRIPTION_MAX_CHARS = 1024
export const SKILL_MD_MAX_BODY_LINES = 500
export const REFERENCE_TOC_THRESHOLD = 100
export const TOC_SEARCH_LINES = 40
const FIXTURES_PREFIX = 'scripts/test/fixtures/'
// Spelled in parts: this linter lives inside a skill, and its own source must
// not name the file that the instruction-file-reference rule forbids.
export const INSTRUCTION_FILE_NAME = ['AGENTS', 'md'].join('.')
// A word character in any script: a letter, a combining mark, a digit or an underscore.
// Names that CommonMark or the shell define in ASCII (an HTML tag or attribute name, a
// shell variable) keep ASCII classes.
const WORD = '\\p{L}\\p{M}\\p{N}_'
const WORD_CHAR = new RegExp(`[${WORD}]`, 'u')
const BOUNDARY_BLOCKER = new RegExp(`[${WORD}./$\\\\-]`, 'u')
const INSTRUCTION_FILE = new RegExp(`(?<![${WORD}])${INSTRUCTION_FILE_NAME.replace('.', '\\.')}(?![${WORD}])`, 'iu')
const SCRIPT_EXTENSIONS = 'mjs|cjs|js|ts|sh|py|rb'
const SCRIPT_EXT = `\\.(?:${SCRIPT_EXTENSIONS})`
// The characters a path does not hold: whitespace, quotes, brackets, the separators
// that join two paths in prose (a comma, a semicolon, an ampersand, a bar), and the NUL
// that stands in for Markdown markup (see MARKUP).
const PATH_BODY = `[^\\s\`'"()<>\\[\\]{}|,;&\\x00]*`
// A home or absolute path, or a relative one that holds a ./ or ../ segment
// (a plain relative path such as scripts/x.mjs stays inside the skill). Leading segments
// before ./ or ../ reject ./ and ../ so repeating ./ or ../ cannot backtrack.
const VARIABLE = `\\$(?:\\{[A-Za-z_]\\w*\\}|[A-Za-z_]\\w*)`
const RELATIVE_DOT_START = `(?:(?!\\.\\.?/)[${WORD}.-]+/)*\\.\\.?/`
const PATH_START = `(?:(?:(?<!~)~|${VARIABLE})?/|${RELATIVE_DOT_START})`
// A path starts where no path character (or an escaping backslash) precedes it: the
// boundary a plain path and a quoted token share.
const PATH_BOUNDARY = `(?<![${WORD}./$\\\\-])`
// Shared definition of an extensionless workspace script under .agents/scripts/ at any
// depth, ending in a word character or hyphen (not continuing with /, -, or .word).
const EXTENSIONLESS_AGENTS_SCRIPT_SRC = `\\.agents/scripts/${PATH_BODY}[${WORD}-](?![${WORD}/-]|\\.[${WORD}])`
const EXTENSIONLESS_AGENTS_SCRIPT_AT = new RegExp(EXTENSIONLESS_AGENTS_SCRIPT_SRC, 'uy')
const PATH_START_AT = new RegExp(PATH_START, 'uy')
const AGENT_PATH_START_AT = /\.(?:agents|claude)\//uy
// Maximal token scanned in one linear pass for plain paths; ${NAME} braces stay in the token.
const PLAIN_TOKEN = new RegExp(`(?:\\$\\{[A-Za-z_]\\w*\\}|[^\\s\`'"()<>\\[\\]{}|,;&\\x00])+`, 'gu')
const TOKEN_EXT_SCAN = new RegExp(`${SCRIPT_EXT}(?![${WORD}/-]|\\.[${WORD}])`, 'gu')
const TOKEN_EXTLESS_END_SCAN = new RegExp(`[${WORD}-](?![${WORD}/-]|\\.[${WORD}])`, 'gu')
const URL_TOKEN = /[^\s`'"()<>[\]{}|\x00]+/g
// Each quote delimits its own body, so a double-quoted path may hold an apostrophe. Inside
// a quoted or backtick span the text is read token by token: a path starting with /, ~/,
// $HOME/, ${HOME}/, ./ or ../, or a relative path (not .agents/ or .claude/) holding a
// ../ segment may hold spaces and runs to its first script extension, a path right after
// any character that cannot be part of one may hold spaces too, a token that is no script
// (x.md, $TOOLS/a.md, //host/a.md) ends before it, and a later path is read on its own.
// A .agents/ or .claude/ start holds no space.
const QUOTED_PATH_START = new RegExp(`${PATH_BOUNDARY}(?:${PATH_START}|\\.(?:agents|claude)/)`, 'gu')
const QUOTED_PATH_START_AT = new RegExp(`(?:${PATH_START}|\\.(?:agents|claude)/)`, 'uy')
const SPACED_PATH_START = new RegExp(`(?:/|(?:~|\\$HOME|\\$\\{HOME\\})/|\\.\\.?/|(?!\\.(?:agents|claude)/)(?:(?!\\.\\./)[${WORD}.-]+/)*\\.\\./)`, 'uy')
const VAR_AT = /\$\{[A-Za-z_]\w*\}/uy
const EXT_AT = /\.([A-Za-z][A-Za-z0-9]*)/uy
const SCRIPT_EXTENSION_SET = new Set(SCRIPT_EXTENSIONS.split('|'))
const QUOTED_SEPARATOR = new Set([' ', '\t', ',', ';', '&', '|', ':'])
// A quoted path may hold the quote of the other kind, but no bracket, brace, separator
// or the NUL that stands in for Markdown markup.
const QUOTED_DISALLOWED = new Set(['\0', '`', '(', ')', '<', '>', '[', ']', '{', '}', '|', ',', ';', '&'])
const CONTINUES_PATH = new RegExp(`[${WORD}/-]`, 'u')
const CONTINUES_EXTENSION = new RegExp(`[${WORD}]`, 'u')
const SHELL_FENCES = new Set(['', 'bash', 'sh', 'shell', 'zsh', 'console'])
const REF_PATH = new RegExp(`(?:^|[\\s(])((?:\\./)?[${WORD}.-]+(?:/[${WORD}.-]+)+)`, 'gmu')
// A site path in an HTML attribute that holds a URL names a URL, not a file next to the
// skill. A srcset value holds a list of URLs. A Markdown link target (an inline link's
// destination or a reference definition's) comes from readMarkdown.
// The attribute names whose value is a URL, not a file next to the skill.
const URL_ATTRIBUTES = new Set(['src', 'href', 'action', 'poster', 'srcset'])
// Such a value is a URL only inside an HTML tag opened before it and not yet closed, on
// this line or on an earlier one, and only a < that Markdown reads as raw HTML starts a
// tag. A tag right before a path is an HTML element that holds an ordinary path. As in
// CommonMark and markdownlint, an element is known by its name (including obsolete HTML
// elements of HTML Living Standard section 16.2); a self-closing tag, a void element and
// a tag closed later on the line are elements too. Any other <name> is a placeholder such
// as <skill-folder>, whose base is unknown.
const HTML_ELEMENTS = new Set(['a', 'abbr', 'acronym', 'address', 'applet', 'article', 'aside', 'audio', 'b', 'basefont', 'bdi', 'bdo', 'bgsound', 'big', 'blink', 'blockquote', 'body', 'button', 'canvas', 'caption', 'center', 'cite', 'code', 'colgroup', 'data', 'datalist', 'dd', 'del', 'details', 'dfn', 'dialog', 'dir', 'div', 'dl', 'dt', 'em', 'fieldset', 'figcaption', 'figure', 'font', 'footer', 'form', 'frame', 'frameset', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'head', 'header', 'hgroup', 'html', 'i', 'iframe', 'ins', 'isindex', 'kbd', 'keygen', 'label', 'legend', 'li', 'listing', 'main', 'map', 'mark', 'marquee', 'math', 'menu', 'menuitem', 'meter', 'multicol', 'nav', 'nextid', 'nobr', 'noembed', 'noframes', 'noscript', 'object', 'ol', 'optgroup', 'option', 'output', 'p', 'param', 'picture', 'plaintext', 'pre', 'progress', 'q', 'rb', 'rp', 'rt', 'rtc', 'ruby', 's', 'samp', 'script', 'search', 'section', 'select', 'slot', 'small', 'spacer', 'span', 'strike', 'strong', 'style', 'sub', 'summary', 'sup', 'svg', 'table', 'tbody', 'td', 'template', 'textarea', 'tfoot', 'th', 'thead', 'time', 'title', 'tr', 'tt', 'u', 'ul', 'var', 'video', 'xmp'])
const VOID_ELEMENTS = new Set(['area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'source', 'track', 'wbr'])
// An emphasis or strikethrough delimiter is no text, so a path starts and ends at one,
// and a backtick that opens no code span is no quote. The lint loop writes this
// character over each of them (readMarkdown's markup); a file that holds a NUL is
// binary and never read.
const MARKUP = '\0'
const SKIP_DIRS = new Set(['node_modules'])

/** The line count of a text the way an editor shows it (a trailing newline does not open a new line). */
export function lineCount(text) {
  if (text === '') return 0
  const n = text.split('\n').length
  return text.endsWith('\n') ? n - 1 : n
}

const FRONTMATTER_RE = /^\uFEFF?---\r?\n(?:([\s\S]*?)\r?\n)?---[ \t]*(?:\r?\n|$)/

/** The SKILL.md body: the text after a leading `---` ... `---` frontmatter block (or all of it without one). */
export function skillBody(text) {
  const m = text.match(FRONTMATTER_RE)
  return m ? text.slice(m[0].length) : text
}

const DOUBLE_QUOTE_ESCAPES = { 0: '\0', a: '\x07', b: '\b', t: '\t', '\t': '\t', n: '\n', v: '\v', f: '\f', r: '\r', e: '\x1b', ' ': ' ', '"': '"', '/': '/', '\\': '\\', N: '\x85', _: '\xa0', L: '\u2028', P: '\u2029' }
const HEX_ESCAPE_LENGTH = { x: 2, u: 4, U: 8 }

/** The character a `\x`, `\u` or `\U` escape's hex digits name, or null when they name none (bad digit, past U+10FFFF, a surrogate). */
function hexEscapeChar(digits, length) {
  if (digits.length !== length || !/^[0-9A-Fa-f]+$/.test(digits)) return null
  const code = parseInt(digits, 16)
  if (code > 0x10ffff || (code >= 0xd800 && code <= 0xdfff)) return null
  return String.fromCodePoint(code)
}

/** `s` without the spaces and tabs at its end. A loop, because an end-anchored regex retries every start of a long run. */
function trimEndBlanks(s) {
  let end = s.length
  while (end > 0 && (s[end - 1] === ' ' || s[end - 1] === '\t')) end--
  return s.slice(0, end)
}

/**
 * The flow scalar (plain, or quoted with `quote`) that starts at `text`'s first character,
 * folded as YAML 1.2 folds it: a line break between two lines is one space, and each
 * empty line between them is one line break; spaces around a break are dropped.
 */
function readFlowScalar(text, quote) {
  let out = ''
  // The spaces and tabs read since the last other character: a line break drops them, any
  // other character keeps them. Held apart from out, so dropping them never copies out.
  let blanks = ''
  let i = quote ? 1 : 0
  while (i < text.length) {
    const c = text[i]
    if (quote && c === quote) {
      if (quote === "'" && text[i + 1] === "'") { out += `${blanks}'`; blanks = ''; i += 2; continue }
      break
    }
    if (!quote && (c === '#' && /[ \t]/.test(text[i - 1] ?? ''))) break
    if (quote === '"' && c === '\\') {
      out += blanks
      blanks = ''
      const e = text[i + 1]
      if (e === '\n') {
        i += 2
        while (text[i] === ' ' || text[i] === '\t') i++
        continue
      }
      const length = HEX_ESCAPE_LENGTH[e]
      const char = length && hexEscapeChar(text.slice(i + 2, i + 2 + length), length)
      if (char) {
        out += char
        i += 2 + length
      } else if (length || e === undefined) {
        // An escape that names no character, or that has no character after it, stays as written.
        out += `\\${e ?? ''}`
        i += 2
      } else {
        // An escape YAML does not know (\q) stays as written too.
        out += DOUBLE_QUOTE_ESCAPES[e] ?? `\\${e}`
        i += 2
      }
      continue
    }
    if (c === ' ' || c === '\t') {
      blanks += c
      i++
      continue
    }
    if (c === '\n') {
      blanks = ''
      let breaks = 0
      i++
      for (;;) {
        while (text[i] === ' ' || text[i] === '\t') i++
        if (text[i] !== '\n') break
        breaks++
        i++
      }
      if (!quote && (text[i] === '#' || i >= text.length)) break
      out += breaks ? '\n'.repeat(breaks) : ' '
      continue
    }
    out += blanks + c
    blanks = ''
    i++
  }
  return quote ? out + blanks : out
}

/** True when `line` holds only spaces and tabs, the only white space YAML knows (String.prototype.trim also drops Unicode spaces). */
const isBlankLine = (line) => /^[ \t]*$/.test(line)

/** The block scalar under a `|` or `>` header, with its chomping and indentation indicators. */
function readBlockScalar(header, lines) {
  const [, style, indicators] = header.match(/^([|>])([1-9+-]*)/)
  const chomp = indicators.match(/[+-]/)?.[0] ?? ''
  let indent = Number(indicators.match(/[1-9]/)?.[0] ?? 0)
  // Without content lines, the longest line sets the indentation (YAML 1.2.2, 8.1.1.1).
  if (!indent) indent = lines.find((l) => !isBlankLine(l))?.match(/^ */)[0].length ?? lines.reduce((longest, l) => Math.max(longest, l.length), 0)
  const pad = ' '.repeat(indent)
  const content = []
  for (const line of lines) {
    if (!isBlankLine(line) && !line.startsWith(' '.repeat(indent || 1))) break
    // A line of white space is empty only up to the indentation; past it, the white space is content.
    content.push(!isBlankLine(line) || (line.length > indent && line.startsWith(pad)) ? line.slice(indent) : '')
  }
  let trailing = 0
  while (content.length && content.at(-1) === '') { content.pop(); trailing++ }
  let out = ''
  let breaks = 0
  let previousMore = false
  for (const [index, line] of content.entries()) {
    if (line === '') { breaks++; continue }
    const more = /^[ \t]/.test(line)
    if (index === breaks) out += '\n'.repeat(breaks)
    else if (style === '|' || more || previousMore) out += '\n'.repeat(breaks + 1)
    else out += breaks ? '\n'.repeat(breaks) : ' '
    out += line
    previousMore = more
    breaks = 0
  }
  if (!out) return chomp === '+' ? '\n'.repeat(trailing) : ''
  if (chomp === '-') return out
  return out + (chomp === '+' ? '\n'.repeat(trailing + 1) : '\n')
}

/** SKILL.md's top-level `description` front matter value as a YAML parser reads it ('' when absent). */
export function descriptionValue(skillMd) {
  const frontmatter = skillMd.replace(/\r\n?/g, '\n').match(FRONTMATTER_RE)
  const lines = (frontmatter?.[1] ?? '').split('\n')
  const start = lines.findIndex((l) => /^description:(?:[ \t]|$)/.test(l))
  if (start < 0) return ''
  const first = lines[start].slice('description:'.length).replace(/^[ \t]+/, '')
  // A top-level value continues on the indented and empty lines below it, and on a
  // column-0 comment line that such a line follows.
  let end = start + 1
  for (let at = end; at < lines.length; at++) {
    if (lines[at].startsWith('#')) continue
    if (/^[^ \t\n]/.test(lines[at])) break
    end = at + 1
  }
  // Comment lines (and a comment after the key) come before the value, and are no part of it.
  const valueLines = [first, ...lines.slice(start + 1, end)]
  let at = 0
  while (at < valueLines.length && /^[ \t]*(?:#|$)/.test(valueLines[at])) at++
  // A block scalar header stands on the key line or on the first value line below it.
  const header = valueLines[at]?.replace(/^[ \t]+/, '') ?? ''
  if (/^[|>]/.test(header)) return readBlockScalar(header, valueLines.slice(at + 1))
  const flow = valueLines.slice(at).join('\n').replace(/^[ \t]+/, '')
  return readFlowScalar(flow, /^["']/.test(flow) ? flow[0] : '')
}

/** True when the first TOC_SEARCH_LINES lines carry a table of contents. */
export function hasTableOfContents(text) {
  const head = text.split('\n').slice(0, TOC_SEARCH_LINES)
  if (head.some((l) => /^#{1,6}\s*(table of contents|contents|tartalomjegyz[eé]k|tartalom|toc)\s*:?\s*$/i.test(l.trim()))) return true
  const anchors = head.join('\n').match(/\]\(#[^)\s]+\)/g) || []
  return anchors.length >= 3
}

/** Every run of backticks in `text`, indexed by run length, so a closing run is found in O(log N). */
function collectTickRuns(text) {
  const tickRuns = new Map()
  for (const run of text.matchAll(/`+/g)) {
    const length = run[0].length
    let list = tickRuns.get(length)
    if (list === undefined) {
      list = []
      tickRuns.set(length, list)
    }
    list.push(run.index)
  }
  return tickRuns
}

function nextClosingRun(tickRuns, length, from) {
  const starts = tickRuns.get(length)
  if (!starts) return -1
  let low = 0
  let high = starts.length
  while (low < high) {
    const middle = (low + high) >> 1
    if (starts[middle] < from) low = middle + 1
    else high = middle
  }
  return low < starts.length ? starts[low] : -1
}

/** Where the closing backtick run matching the run at `at` starts and ends, or null when unclosed. */
function closingBackticks(text, at, tickRuns) {
  let open = at + 1
  while (text[open] === '`') open += 1
  const close = nextClosingRun(tickRuns, open - at, open)
  return close === -1 ? null : { open, close, closeEnd: close + (open - at) }
}

/** Decodes a percent-encoded link destination the way CommonMark renderers do; a bad escape stays as written. */
function decodeUriSafe(destination) {
  try { return decodeURI(destination) } catch { return destination }
}

/**
 * Every path-like reference in a markdown text: markdown link destinations, and
 * tokens inside backticks or bare in the text that look like relative paths. Fenced
 * and indented code is an example, so it names no reference. Returned raw; resolve
 * them against the referring file's folder.
 */
export function extractReferences(text) {
  const out = new Set()
  const read = readMarkdown(text)
  for (const { destination } of read.links) out.add(decodeUriSafe(destination.split('#')[0].split('?')[0]))
  const code = new Set([...read.examples, ...read.fences])
  for (const [index, line] of text.split(/\r\n|\n|\r/).entries()) {
    if (code.has(index)) continue
    const columns = read.markup.get(index)
    const masked = columns ? line.split('').map((unit, column) => (columns.has(column) ? MARKUP : unit)).join('') : line
    if (masked.includes('`')) {
      const tickRuns = collectTickRuns(masked)
      for (let at = masked.indexOf('`'); at !== -1 && at < masked.length; at = masked.indexOf('`', at)) {
        const span = closingBackticks(masked, at, tickRuns)
        if (span === null) {
          while (masked[at] === '`') at += 1
          continue
        }
        for (const tok of masked.slice(span.open, span.close).split(/\s+/)) out.add(tok)
        at = span.closeEnd
      }
    }
    for (const m of line.matchAll(REF_PATH)) out.add(m[1])
  }
  const clean = new Set()
  for (let r of out) {
    r = r.replace(/^['"(]+|['"),.;:]+$/g, '').split('#')[0].split('?')[0]
    if (!r || /^[a-z][a-z0-9+.-]*:/i.test(r) || r.startsWith('/') || r.startsWith('~') || r.startsWith('$') || r.includes('{') || r.includes('*')) continue
    clean.add(r)
  }
  return [...clean]
}

/** A path's real path, or null when it cannot be resolved (a dangling link, or a loop: ELOOP). */
function realOrNull(p) {
  try { return realpathSync(p) } catch { return null }
}

function listFiles(dir, base = dir, baseReal = realOrNull(base), seen = new Set([realOrNull(dir)])) {
  const out = []
  for (const name of readdirSync(dir)) {
    if (name.startsWith('.') || SKIP_DIRS.has(name)) continue
    const p = join(dir, name)
    const real = realOrNull(p)
    if (real === null) continue
    let st
    try { st = statSync(p) } catch { continue }
    if (st.isDirectory()) {
      // Enter a folder once, and a symlinked one only when it stays inside the skill.
      const inside = real === baseReal || real.startsWith(baseReal + sep)
      if (seen.has(real) || (lstatSync(p).isSymbolicLink() && !inside)) continue
      seen.add(real)
      out.push(...listFiles(p, base, baseReal, seen))
    } else if (st.isFile()) out.push(relative(base, p).split(sep).join('/'))
  }
  return out
}

/** The relative markdown link destinations of a text outside code (the references that must exist). */
export function linkTargets(text) {
  const out = new Set()
  for (const { destination } of readMarkdown(text).links) {
    const t = decodeUriSafe(destination.split('#')[0].split('?')[0])
    if (!t || /^[a-z][a-z0-9+.-]*:/i.test(t) || t.startsWith('/') || t.startsWith('~') || t.startsWith('$')) continue
    out.add(t)
  }
  return out
}

/** Resolve a raw reference from a file inside the skill to a skill-relative path, or null when it leaves the skill. */
function resolveRef(skillDir, fromRel, raw) {
  const abs = normalize(resolve(skillDir, dirname(fromRel), raw))
  const rel = relative(skillDir, abs)
  if (!rel || rel.startsWith('..') || resolve(skillDir, rel) !== abs) return null
  return rel.split(sep).join('/')
}

/** True when exactly one backslash stands right before `at`: the only escape Claude Code honors for an argument placeholder. */
const argumentEscaped = (line, at) => line[at - 1] === '\\' && line[at - 2] !== '\\'

const unquote = (value) => value.replace(/^(["'])(.*)\1$/, '$2')

/** A YAML block-map line whose key is `key`, plain or quoted; group 0 ends at the colon. */
const keyLine = (key) => new RegExp(`^(["']?)${key}\\1:(?=[ \\t]|$)`)
const YAML_COMMENT = /(?:^|[ \t])#.*$/

/**
 * The front matter line index of `argument-hint` as a direct child of a top-level
 * `metadata:` block map (-1 when absent): the first indented line after `metadata:` sets
 * the child indentation, and the map ends at the next line with less indentation.
 */
function metadataHintLine(lines) {
  const start = lines.findIndex((l) => /^metadata:[ \t]*(?:#.*)?$/.test(l))
  if (start < 0) return -1
  let indent = null
  for (let index = start + 1; index < lines.length; index++) {
    const line = lines[index]
    if (/^[ \t]*(?:#.*)?$/.test(line)) continue
    const own = line.match(/^[ \t]*/)[0]
    if (own === '') return -1
    if (indent === null) indent = own
    if (own.length < indent.length) return -1
    if (own === indent && keyLine('argument-hint').test(line.slice(own.length))) return index
  }
  return -1
}

/**
 * SKILL.md's argument front matter: the line index of a top-level `argument-hint` and of
 * a top-level `arguments` key and of `metadata.argument-hint` (-1 when absent), and the
 * names `arguments` declares (a space-separated string, or a flow or block YAML list).
 */
function argumentFrontmatter(skillMd) {
  const lines = (skillMd.match(FRONTMATTER_RE)?.[1] ?? '').split('\n')
  const hintLine = lines.findIndex((l) => keyLine('argument-hint').test(l))
  const metaHintLine = metadataHintLine(lines)
  const start = lines.findIndex((l) => keyLine('arguments').test(l))
  if (start < 0) return { hintLine, metaHintLine, argumentsLine: -1, names: [] }
  const value = lines[start].replace(keyLine('arguments'), '').replace(YAML_COMMENT, '').trim()
  let names
  if (value.startsWith('[')) {
    let flow = value
    for (let index = start + 1; !flow.includes(']') && index < lines.length; index++) flow += ` ${lines[index].replace(YAML_COMMENT, '').trim()}`
    names = flow.slice(1).replace(/\].*$/, '').split(',').map((n) => unquote(n.trim()))
  } else if (value) names = unquote(value).split(/[ \t]+/)
  else {
    names = []
    for (const line of lines.slice(start + 1)) {
      if (/^[ \t]*(?:#.*)?$/.test(line)) continue
      const item = line.replace(YAML_COMMENT, '').match(/^[ \t]*-[ \t]+(.*?)[ \t]*$/)
      if (!item) break
      names.push(unquote(item[1]))
    }
  }
  return { hintLine, metaHintLine, argumentsLine: start, names: names.filter((n) => n !== '') }
}

const ARGUMENTS_PLACEHOLDER = new RegExp(`\\$ARGUMENTS(?:\\[\\d+\\])?(?![${WORD}])`, 'gu')
const DOLLAR_DIGIT = /\$\d/g
const INLINE_SHELL = /(?<!\S)!`([^`]*)`/g
const SHELL_FENCE_OPEN = /^[ \t]*(`{3,})!/
const FENCE_CLOSE_LINE = /^[ \t]*(`{3,})[ \t]*$/
const placeholderPattern = (names) => new RegExp(
  [`\\$ARGUMENTS(?:\\[\\d+\\])?(?![${WORD}])`, '\\$\\d', ...names.map((n) => `\\$${n.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(?![${WORD}])`)].join('|'),
  'gu',
)
/** The matches of `pattern` in `text` that no single backslash escapes. */
const unescapedMatches = (text, pattern) => [...text.matchAll(pattern)].filter((m) => !argumentEscaped(text, m.index))

/** Findings of the three argument rules, which read SKILL.md alone. */
function lintArguments(skillMd, add) {
  const { hintLine, metaHintLine, argumentsLine, names } = argumentFrontmatter(skillMd)
  const commandForm = 'write the command form (for example /skill-name <command> [options]) in the body next to $ARGUMENTS'
  const outsideSpec = 'is outside the six spec fields, so claude.ai upload and the Skills API fail (they allow only name, description, license, compatibility, metadata and allowed-tools)'
  if (hintLine >= 0) {
    add('non-portable-argument-key', 'SKILL.md', `line ${hintLine + 2}: a top-level argument-hint key ${outsideSpec}; drop it and ${commandForm}`)
  }
  if (metaHintLine >= 0) {
    add('non-portable-argument-key', 'SKILL.md', `line ${metaHintLine + 2}: argument-hint under metadata: reuses a front matter field name, which the Claude Code docs say not to do, and Claude Code does not read it there; drop it and ${commandForm}`)
  }
  if (argumentsLine >= 0) {
    add('non-portable-argument-key', 'SKILL.md', `line ${argumentsLine + 2}: a top-level arguments key ${outsideSpec}; drop it, use $ARGUMENTS in the body, and ${commandForm}`)
  }
  const lines = skillMd.split('\n')
  const frontmatter = skillMd.match(FRONTMATTER_RE)
  const bodyStart = frontmatter ? lineCount(frontmatter[0]) : 0
  const placeholders = placeholderPattern(names)
  let fence = null
  let bodyArguments = false
  for (let index = bodyStart; index < lines.length; index++) {
    const line = lines[index]
    if (!bodyArguments && unescapedMatches(line, ARGUMENTS_PLACEHOLDER).length > 0) bodyArguments = true
    let shellParts
    if (fence !== null) {
      const close = line.match(FENCE_CLOSE_LINE)
      if (close && close[1].length >= fence) { fence = null; continue }
      shellParts = [line]
    } else {
      const open = line.match(SHELL_FENCE_OPEN)
      if (open) { fence = open[1].length; continue }
      shellParts = [...line.matchAll(INLINE_SHELL)].map((m) => m[1])
    }
    for (const part of shellParts) {
      for (const m of unescapedMatches(part, placeholders)) {
        add('argument-in-shell-line', 'SKILL.md', `line ${index + 1}: ${m[0]} is substituted into a ! shell command before it runs, unquoted; give the argument to the agent in the text and let it run the command`)
      }
    }
  }
  if (metaHintLine < 0 && hintLine < 0 && argumentsLine < 0 && !bodyArguments) return
  for (let index = bodyStart; index < lines.length; index++) {
    for (const m of unescapedMatches(lines[index], DOLLAR_DIGIT)) {
      add('unescaped-dollar-digit', 'SKILL.md', `line ${index + 1}: ${m[0]} is replaced by an argument when the skill gets one; write \\${m[0]} for a literal dollar, or $ARGUMENTS[${m[0].slice(1)}] for an argument`)
    }
  }
}

// CommonMark reads a CR, an LF or a CR LF as a line ending, and a leading UTF-8 BOM
// is ignored so frontmatter rules run consistently across editors and platforms.
const readText = (path) => readFileSync(path, 'utf8').replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n')

/** All findings for one skill folder (one that holds a SKILL.md). */
export function lintSkill(skillDir) {
  const findings = []
  const add = (rule, file, message) => findings.push({ skill: skillDir, rule, file, message })
  const skillMd = readText(join(skillDir, 'SKILL.md'))

  const frontmatter = skillMd.match(FRONTMATTER_RE)
  if (frontmatter) {
    for (const [index, line] of (frontmatter[1] ?? '').split('\n').entries()) {
      const entry = line.match(/^([^\s:#][^:\r\n]*):(?:[ \t]+|$)(.*)$/)
      if (!entry) continue
      const [, key, raw] = entry
      const value = raw.trimStart()
      if (!value || /^[#'"]/.test(value)) continue
      if (/^[|>](?:[1-9][+-]?|[+-][1-9]?)?(?:[ \t]+#.*|[ \t]*)$/.test(value)) continue
      if (value.includes(': ') || value.includes(' #') || /^[\[\]{},&*!|>%@`]/.test(value) || /^[-?:](?:[ \t]|$)/.test(value)) {
        add('frontmatter-plain-scalar', 'SKILL.md', `line ${index + 2}: ${key} has an unsafe plain scalar; quote the value or use a block scalar`)
      }
    }
  }

  const descriptionLength = [...descriptionValue(skillMd)].length
  if (descriptionLength > DESCRIPTION_MAX_CHARS) {
    add('description-too-long', 'SKILL.md', `description is ${descriptionLength} characters (max ${DESCRIPTION_MAX_CHARS}); put the main use case first and shorten the rest`)
  }

  const body = skillBody(skillMd)
  const bodyLines = lineCount(body)
  if (bodyLines > SKILL_MD_MAX_BODY_LINES) {
    add('skill-md-too-long', 'SKILL.md', `SKILL.md body is ${bodyLines} lines (max ${SKILL_MD_MAX_BODY_LINES}); move detail into reference files linked from SKILL.md`)
  }

  lintArguments(skillMd, add)

  const files = listFiles(skillDir).filter((f) => f !== 'SKILL.md')
  // Check exact letter case via directory listings so macOS and Linux match identically.
  const dirEntries = new Map()
  const entriesOf = (dir) => {
    let set = dirEntries.get(dir)
    if (set === undefined) {
      try { set = new Set(readdirSync(dir)) } catch { set = null }
      dirEntries.set(dir, set)
    }
    return set
  }
  const exactExists = (rel) => {
    let cur = skillDir
    for (const part of rel.split('/')) {
      const entries = entriesOf(cur)
      if (!entries || !entries.has(part)) return false
      cur = join(cur, part)
    }
    return existsSync(cur)
  }
  // A file is identified by its real path: a reference through a symlink that
  // stays inside the skill reaches the same file as its real name.
  const byReal = new Map(files.map((f) => [realOrNull(join(skillDir, f)), f]))
  const canon = (fromRel, raw) => {
    const rel = resolveRef(skillDir, fromRel, raw)
    if (rel === null || !exactExists(rel)) return null
    return byReal.get(realOrNull(join(skillDir, rel))) ?? null
  }

  for (const f of files) {
    if (!f.startsWith('references/') || !f.endsWith('.md')) continue
    const text = readText(join(skillDir, f))
    const n = lineCount(text)
    if (n > REFERENCE_TOC_THRESHOLD && !hasTableOfContents(text)) {
      add('reference-missing-toc', f, `${n} lines and no table of contents in its first ${TOC_SEARCH_LINES} lines`)
    }
  }

  // References from SKILL.md: the files its body reaches (any path-like mention of an
  // existing file), and the links that point to nothing.
  const fromSkill = new Set()
  for (const raw of extractReferences(body)) {
    const rel = canon('SKILL.md', raw)
    if (rel !== null) fromSkill.add(rel)
  }
  for (const raw of linkTargets(body)) {
    const rel = resolveRef(skillDir, 'SKILL.md', raw)
    if (rel === null) continue
    if (rel === 'SKILL.md' || exactExists(rel)) continue
    add('missing-reference', 'SKILL.md', `links to "${raw}", which does not exist in the skill`)
  }

  // References made BY the supporting files SKILL.md refers to: a file reached
  // only that way sits two levels deep.
  const fromHelpers = new Map()
  for (const f of fromSkill) {
    if (!/\.(md|txt)$/i.test(f)) continue
    const text = readText(join(skillDir, f))
    for (const raw of extractReferences(text)) {
      // Relative to the referring file first, then to the skill root: authors
      // write both (`details.md` next to it, `scripts/x.py` from the root).
      const rel = canon(f, raw) ?? canon('SKILL.md', raw)
      if (rel === null || rel === f) continue
      if (!fromHelpers.has(rel)) fromHelpers.set(rel, new Set())
      fromHelpers.get(rel).add(f)
    }
  }
  for (const [target, sources] of fromHelpers) {
    if (fromSkill.has(target)) continue
    add('nested-reference', target, `referred to only from ${[...sources].sort().join(', ')}, not from SKILL.md (keep references one level deep)`)
  }

  // Every helper file needs a real markdown link from SKILL.md's body; the nested
  // ones are already reported above.
  const linked = new Set()
  for (const raw of linkTargets(body)) {
    const rel = canon('SKILL.md', raw)
    if (rel !== null) linked.add(rel)
  }
  for (const f of files) {
    if (linked.has(f) || f.startsWith(FIXTURES_PREFIX) || (fromHelpers.has(f) && !fromSkill.has(f))) continue
    add('unlinked-helper', f, 'SKILL.md does not link it with a markdown link [text](path)')
  }

  for (const f of ['SKILL.md', ...files]) {
    if (f.startsWith(FIXTURES_PREFIX)) continue
    const text = f === 'SKILL.md' ? skillMd : readText(join(skillDir, f))
    // A NUL byte marks a binary file, which names nothing.
    if (text.includes('\0')) continue
    // Only SKILL.md has front matter, and it is YAML, not a Markdown block: the body is
    // read on its own and every line it returns is shifted down to its file line.
    const isMarkdown = f.toLowerCase().endsWith('.md')
    const markdownText = f === 'SKILL.md' ? body : text
    const shift = f === 'SKILL.md' ? lineCount(text) - lineCount(markdownText) : 0
    const read = isMarkdown ? readMarkdown(markdownText) : { examples: new Set(), fences: new Set(), nonShellFences: new Set(), definitions: [], markup: new Map(), links: [], tags: new Map(), contentStarts: new Map(), blockIds: new Map() }
    const examples = new Set([...read.examples].map((line) => line + shift))
    const fences = new Set([...read.fences].map((line) => line + shift))
    const nonShellFences = new Set([...read.nonShellFences].map((line) => line + shift))
    const definitions = read.definitions.map((d) => ({ ...d, line: d.line + shift }))
    const markup = new Map([...read.markup].map(([line, columns]) => [line + shift, columns]))
    const links = read.links.map((d) => ({ ...d, line: d.line + shift }))
    const tags = new Map([...read.tags].map(([line, columns]) => [line + shift, columns]))
    const contentStarts = new Map([...read.contentStarts].map(([line, column]) => [line + shift, column]))
    const blockIds = new Map([...read.blockIds].map(([line, id]) => [line + shift, id]))
    // A link target: an inline link's destination or a reference definition's. A
    // footnote definition ([^1]: ...) is text, not a link target.
    const targets = new Set([...definitions.filter((d) => !d.label.startsWith('[^')), ...links].map((d) => `${d.line}:${d.column}`))
    // State of an HTML tag left open by an earlier line, or null when none: a tag stays
    // a tag after a line break, and a blank line, an example line or a fence ends the carry.
    let carriedTag = null
    const rawLines = text.split('\n')
    const laterCache = { blockEnd: -1, lastClose: null }
    for (const [index, line] of rawLines.entries()) {
      const example = examples.has(index)
      const nonShellOpener = nonShellFences.has(index)
      if (INSTRUCTION_FILE.test(line)) add('instruction-file-reference', f, `line ${index + 1} names ${INSTRUCTION_FILE_NAME}; a skill stands alone, so write the rule into the skill instead`)
      // Columns are UTF-16 offsets, so the line is split into code units.
      const columns = markup.get(index)
      const masked = columns && columns.size > 0 ? line.split('').map((unit, column) => (columns.has(column) ? MARKUP : unit)).join('') : line
      const tagStarts = tags.get(index) ?? new Set()
      // A continuation line of a tag inside a container starts with the container prefix,
      // which is no part of the tag; the content column is where the block content begins.
      const trim = carriedTag === null ? 0 : contentStarts.get(index) ?? 0
      const segment = trim === 0 ? masked : masked.slice(trim)
      // In SKILL.md the front matter is YAML, where a single-quoted scalar doubles ''.
      const yaml = f === 'SKILL.md' && index < shift
      const isMdBody = isMarkdown && index >= shift
      let tagContext = null
      let endedMap = null
      let sameLineCloses = null
      if (!example && !nonShellOpener) {
        for (const { path, index: matchIndex } of scriptPaths(segment, yaml)) {
          // A path that starts with // is a URL, with a scheme (https://host/app.js) or without one.
          if (path.startsWith('//')) continue
          if (path.startsWith('/')) {
            if (targets.has(`${index}:${trim + matchIndex}`)) continue
            if (tagContext === null) tagContext = buildTagContext(carriedTag, segment, tagStarts, trim)
            if (tagContext.isWebUrlAttr(matchIndex)) continue
            if (endedMap === null && segment[matchIndex - 1] === '>') endedMap = collectEndedTags(segment, tagContext.carryClosedTag)
            const placeholder = endedMap !== null ? endedMap.get(matchIndex) ?? null : null
            // An autolink such as <https://host> is a link, not a placeholder.
            const autolink = placeholder !== null && placeholder.text !== '' && (AUTOLINK.test(placeholder.text) || EMAIL_AUTOLINK.test(placeholder.text))
            if (placeholder !== null && !autolink && !placeholder.closing && !placeholder.selfClosing) {
              const name = placeholder.name.toLowerCase()
              if (!HTML_ELEMENTS.has(name) && !VOID_ELEMENTS.has(name)) {
                const afterStart = matchIndex + path.length
                if (sameLineCloses === null) {
                  sameLineCloses = isMdBody ? rawLineLastCloses(rawLines, index, tags) : plainLineLastCloses(segment)
                }
                const sameLineClosed = (sameLineCloses.get(name) ?? -1) >= (isMdBody ? trim + afterStart : afterStart)
                if (!sameLineClosed && !closedLater(rawLines, index, name, { examples, fences, blockIds, isMarkdown, shift, frontmatter: f === 'SKILL.md', tags }, laterCache)) continue
              }
            }
          }
          // A path with * or ? is a glob, a pattern rather than a file.
          if (/[*?]/.test(path)) continue
          // A backslash in a candidate is read as an escape or a regex, not as part of a path.
          if (path.includes('\\')) continue
          // A * or ~ that is text right before a path makes a pattern such as **/x.mjs.
          const beforeChar = matchIndex > 0 ? segment[matchIndex - 1] : ''
          if (beforeChar === '*' || beforeChar === '~') continue
          if (leavesSkill(skillDir, f, path)) add('outside-script-reference', f, `line ${index + 1} names ${path}, a script outside the skill; move it into the skill's scripts/ folder so the skill can be copied as one folder`)
        }
      }
      const containerBlank = isMdBody && !contentStarts.has(index)
      if (example || fences.has(index) || containerBlank) carriedTag = null
      else {
        if (tagContext === null) tagContext = buildTagContext(carriedTag, segment, tagStarts, trim)
        carriedTag = tagContext.carriedOut
      }
    }
  }
  return findings
}

/**
 * A line with its tabs expanded to the next multiple of four columns, as CommonMark
 * counts them, and for each column the index of the raw character that fills it.
 */
const expandTabs = (raw) => {
  let line = ''
  const starts = []
  for (let index = 0; index < raw.length; index++) {
    const width = raw[index] === '\t' ? 4 - (line.length % 4) : 1
    line += raw[index] === '\t' ? ' '.repeat(width) : raw[index]
    for (let i = 0; i < width; i++) starts.push(index)
  }
  return { line, starts }
}

// The link reference definition grammar of commonmark.js 0.31.2 (parseReference in
// lib/inlines.js). It runs on the raw paragraph text, because commonmark.js allows
// only spaces, not tabs, between the parts of a definition.
const ESCAPABLE = "[!\"#$%&'()*+,./:;<=>?@[\\\\\\]^_`{|}~-]"
const TITLE_CHAR = (quote) => `(?:\\\\[\\s\\S]|[^\\\\${quote}\\x00])*`
const LINK_TITLE_AT = new RegExp(`(?:"${TITLE_CHAR('"')}"|'${TITLE_CHAR("'")}'|\\(${TITLE_CHAR('()')}\\))`, 'y')
const ESCAPABLE_CHAR = new RegExp(`^${ESCAPABLE}`)
const LINK_LABEL_AT = /\[(?:[^\\[\]]|\\.){0,1000}\]/sy
const ANGLE_DESTINATION_AT = /<(?:[^<>\n\\\x00]|\\.)*>/y
const SPACES_AND_A_LINE_BREAK_AT = / *(?:\n *)?/y
const LINE_END_AT = / *(?:\n|$)/y

const execAt = (pattern, s, at) => {
  pattern.lastIndex = at
  return pattern.exec(s)
}

const skipAt = (pattern, s, from) => from + (execAt(pattern, s, from)?.[0].length ?? 0)

/**
 * Where a bare link destination that starts at `start` in `s` ends (commonmark.js
 * parseLinkDestination), or -1 when none starts there. It ends at whitespace or at a )
 * that closes no (, and it is empty only before a ). When a non-whitespace span is long,
 * `cache` precomputes every starting offset in it in one pass so repeated `[a](` runs
 * stay linear.
 */
function bareDestinationEnd(s, start, cache = null) {
  if (cache !== null && cache.has(start)) return cache.get(start)
  let pos = start
  let depth = 0
  let char = ''
  while (pos < s.length) {
    if (cache !== null && pos - start === 64) {
      let chunkEnd = start
      while (chunkEnd < s.length && !/[ \t\n\v\f\r]/.test(s[chunkEnd])) chunkEnd += 1
      const validPositions = []
      const depths = []
      const isClose = []
      let d = 0
      for (let p = start; p < chunkEnd; ) {
        validPositions.push(p)
        depths.push(d)
        const c = s[p]
        isClose.push(c === ')')
        if (c === '\\' && ESCAPABLE_CHAR.test(s[p + 1] ?? '')) p += 2
        else {
          if (c === '(') d += 1
          else if (c === ')') d -= 1
          p += 1
        }
      }
      const stopForDepth = new Map([[d, chunkEnd]])
      for (let k = validPositions.length - 1; k >= 0; k -= 1) {
        const dk = depths[k]
        const pk = validPositions[k]
        if (isClose[k]) stopForDepth.set(dk, pk)
        cache.set(pk, stopForDepth.get(dk) ?? -1)
      }
      if (cache.has(start)) return cache.get(start)
    }
    char = s[pos]
    if (char === '\\' && ESCAPABLE_CHAR.test(s[pos + 1] ?? '')) pos += 2
    else if (char === '(') {
      depth += 1
      pos += 1
    } else if (char === ')') {
      if (depth === 0) break
      depth -= 1
      pos += 1
    } else if (/[ \t\n\v\f\r]/.test(char)) break
    else pos += 1
  }
  return (pos === start && char !== ')') || depth !== 0 ? -1 : pos
}

/**
 * The link reference definition starting at `start` of `s`: its length, its label, where
 * its destination starts (after the < of the angle form) and the text of the destination.
 * Null when `s` does not start with one at `start`.
 */
function referenceDefinition(s, start = 0, destCache = null) {
  const label = execAt(LINK_LABEL_AT, s, start)
  if (!label || label[0].length > 1001 || s[start + label[0].length] !== ':' || label[0].slice(1, -1).trim() === '') return null
  let pos = skipAt(SPACES_AND_A_LINE_BREAK_AT, s, start + label[0].length + 1)
  const angle = execAt(ANGLE_DESTINATION_AT, s, pos)
  const destination = angle ? pos + 1 : pos
  if (angle) pos += angle[0].length
  else {
    pos = s[pos] === '<' ? -1 : bareDestinationEnd(s, pos, destCache)
    if (pos === -1) return null
  }
  const beforeTitle = pos
  const text = s.slice(destination, angle ? pos - 1 : pos)
  pos = skipAt(SPACES_AND_A_LINE_BREAK_AT, s, pos)
  const title = pos === beforeTitle ? null : execAt(LINK_TITLE_AT, s, pos)
  // A title that the line does not end after is dropped, and the line has to end after the destination.
  for (const end of title ? [pos + title[0].length, beforeTitle] : [beforeTitle]) {
    if (execAt(LINE_END_AT, s, end) !== null) return { length: skipAt(LINE_END_AT, s, end) - start, label: label[0], destination: destination - start, text }
  }
  return null
}

/**
 * The link reference definitions a paragraph starts with, read as commonmark.js does
 * when the paragraph ends or turns into a setext heading, and the text after them.
 */
function paragraphDefinitions(paragraph) {
  const content = paragraph.lines.map((line) => `${line.text}\n`).join('')
  const definitions = []
  const destCache = new Map()
  let offset = 0
  for (let found; content[offset] === '[' && (found = referenceDefinition(content, offset, destCache)); offset += found.length) {
    definitions.push({ label: found.label, ...locate(paragraph, offset + found.destination), destination: found.text })
  }
  return { definitions, rest: content.slice(offset), restOffset: offset }
}

/** The line and raw column of an offset in a block's text (its lines joined by line breaks). */
function locate(block, offset) {
  // Where each line starts in the text, computed once per block.
  if (!block.offsets) {
    block.offsets = [0]
    for (const line of block.lines.slice(0, -1)) block.offsets.push(block.offsets.at(-1) + line.text.length + 1)
  }
  let low = 0
  let high = block.lines.length - 1
  while (low < high) {
    const middle = (low + high + 1) >> 1
    if (block.offsets[middle] <= offset) low = middle
    else high = middle - 1
  }
  return { line: block.lines[low].index, column: block.lines[low].start + offset - block.offsets[low] }
}

// The inline grammar of commonmark.js 0.31.2 (lib/inlines.js, lib/common.js) as far as it
// decides which *, _ and ~ are emphasis or strikethrough delimiters: a code span, an
// escape, an autolink or raw HTML hides them, and a link closes the spans inside its
// text. A character next to a run is classified by its UTF-16 unit, as both commonmark.js
// and micromark do, so a character outside the BMP (an emoji) counts as a letter; Unicode
// punctuation is every P and S character. The ~
// is GFM strikethrough as micromark 4.0.3 with micromark-extension-gfm-strikethrough
// 2.1.0 reads it: a run of one or two tildes, flanking like *, closed by a run of the
// same length (a longer run is text), and a * or _ run next to a ~ may open or close on
// that side.
const PUNCTUATION = /^[\p{P}\p{S}]/u
// A character that continues a path when it stands before ~ (see SCRIPT_PATH).
const PATH_CHARACTER = new RegExp(`[${WORD}./$\\\\~-]`, 'u')
const INLINE_HTML_SRC = `(?:<[A-Za-z][A-Za-z0-9-]*(?:\\s+[a-zA-Z_:][a-zA-Z0-9:._-]*(?:\\s*=\\s*(?:[^"'=<>\`\\x00-\\x20]+|'[^']*'|"[^"]*"))?)*\\s*/?>|</[A-Za-z][A-Za-z0-9-]*\\s*[>]|<!-->|<!--->|<!--[\\s\\S]*?-->|[<][?][\\s\\S]*?[?][>]|<![A-Za-z]+[^>]*>|<!\\[CDATA\\[[\\s\\S]*?\\]\\]>)`
const INLINE_HTML_AT = new RegExp(INLINE_HTML_SRC, 'y')
const AUTOLINK_SRC = `<[A-Za-z][A-Za-z0-9.+-]{1,31}:[^<>\\x00-\\x20]*>`
const AUTOLINK = new RegExp(`^${AUTOLINK_SRC}$`, 'i')
const AUTOLINK_AT = new RegExp(AUTOLINK_SRC, 'iy')
const EMAIL_AUTOLINK_SRC = `<[a-zA-Z0-9.!#$%&'*+/=?^_\`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*>`
const EMAIL_AUTOLINK = new RegExp(`^${EMAIL_AUTOLINK_SRC}$`)
const EMAIL_AUTOLINK_AT = new RegExp(EMAIL_AUTOLINK_SRC, 'y')
const TICKS_AT = /`+/y
const RAW_HTML_TAG_START = /^<\/?[A-Za-z]/
const normalizeLabel = (label) => label.slice(1, -1).trim().replace(/[ \t\r\n]+/g, ' ').toLowerCase().toUpperCase()

/**
 * How the text of one paragraph or heading reads inline. markup holds the offsets of the
 * *, _ and ~ characters that open or close emphasis, strong emphasis or strikethrough
 * (every other one is text), and of the backticks that open no code span, so a path
 * check reads neither as a quote. destinations holds the offsets where the destination
 * of an inline link or image starts, and autolinks those where the address of an
 * automatic link starts, both with the text of the address. labels holds the normalized
 * labels of the document's link reference definitions.
 */
function readInline(s, labels) {
  const used = new Set()
  const destinations = []
  const autolinks = []
  // Where a raw HTML tag or closing tag starts: a < anywhere else is text, not a tag.
  const tags = new Set()
  // The delimiter stack and the bracket stack of commonmark.js, as linked lists.
  let head = null
  let top = null
  let brackets = null
  // micromark resolves emphasis and strikethrough in the order their first run appears.
  let firstKind = null
  const remove = (delimiter) => {
    if (delimiter.previous === null) head = delimiter.next
    else delimiter.previous.next = delimiter.next
    if (delimiter.next === null) top = delimiter.previous
    else delimiter.next.previous = delimiter.previous
  }

  // Matches the delimiters of one kind (emphasis: * and _, or strike: ~) after bottom
  // and before end, and turns the rest of that kind into text: each closer, left to
  // right, takes the nearest opener it may close (commonmark.js processEmphasis). As
  // micromark resolves strikethrough, the two kinds are matched in separate passes, and
  // inside a span both are matched again on their own, strike first.
  const resolve = (kind, bottom, end) => {
    const first = () => (bottom === null ? head : bottom.next)
    // Where the search for an opener stops, by position rather than node reference so
    // removing an earlier delimiter keeps the bound active in O(1) per search.
    const openersBottom = new Map()
    const bottomPos = bottom === null ? -1 : bottom.start
    for (let closer = first(); closer !== null && closer !== end; ) {
      if (closer.kind !== kind || !closer.canClose) {
        closer = closer.next
        continue
      }
      const key = kind === 'strike' ? `~${closer.left}` : `${closer.char}${closer.canOpen}${closer.size % 3}`
      const limitPos = openersBottom.get(key) ?? bottomPos
      let opener = closer.previous
      for (; opener !== null && opener !== bottom && opener.start > limitPos; opener = opener.previous) {
        if (opener.kind !== kind || !opener.canOpen || opener.char !== closer.char) continue
        // The rule of 3 counts the whole runs, as the CommonMark spec and commonmark.js do.
        if (kind === 'strike' ? opener.left === closer.left : !((opener.canClose || closer.canOpen) && closer.size % 3 !== 0 && (opener.size + closer.size) % 3 === 0)) break
      }
      if (opener === null || opener === bottom || opener.start <= limitPos) {
        openersBottom.set(key, closer.previous === null ? -1 : closer.previous.start)
        const next = closer.next
        // A closer that cannot open is text once no opener takes it.
        if (!closer.canOpen) remove(closer)
        closer = next
        continue
      }
      const count = kind === 'strike' ? closer.left : opener.left > 1 && closer.left > 1 ? 2 : 1
      // An opener gives the characters next to the span, its last ones, and a closer its first ones.
      for (let i = 0; i < count; i++) {
        used.add(opener.start + opener.front + opener.left - 1 - i)
        used.add(closer.start + closer.front + i)
      }
      opener.left -= count
      closer.left -= count
      closer.front += count
      resolve('strike', opener, closer)
      resolve('emphasis', opener, closer)
      if (opener.left === 0) remove(opener)
      if (closer.left === 0) {
        const next = closer.next
        remove(closer)
        closer = next
      }
    }
    for (let delimiter = first(); delimiter !== null && delimiter !== end; ) {
      const next = delimiter.next
      if (delimiter.kind === kind) remove(delimiter)
      delimiter = next
    }
  }

  const addBracket = (index, image) => {
    if (brackets !== null) brackets.bracketAfter = true
    brackets = { previous: brackets, previousDelimiter: top, index, image, active: true, bracketAfter: false }
  }
  const bareCache = new Map()
  const lastCloseParen = s.lastIndexOf(')')
  const lastGt = s.lastIndexOf('>')
  const lastCommentEnd = s.lastIndexOf('-->')
  const lastPiEnd = s.lastIndexOf('?>')
  const lastCdataEnd = s.lastIndexOf(']]>')
  const noTitleQuote = { '"': false, "'": false }
  // A ] that closes a link or an image returns where the link ends, else the position after it.
  const closeBracket = (at) => {
    const after = at + 1
    const opener = brackets
    if (opener === null) return after
    brackets = opener.previous
    if (!opener.active) return after
    let end = -1
    if (s[after] === '(' && after + 1 <= lastCloseParen) {
      let pos = skipAt(SPACES_AND_A_LINE_BREAK_AT, s, after + 1)
      const angle = execAt(ANGLE_DESTINATION_AT, s, pos)
      const destination = angle ? pos + 1 : pos
      pos = angle ? pos + angle[0].length : s[pos] === '<' ? -1 : bareDestinationEnd(s, pos, bareCache)
      const text = pos === -1 ? '' : s.slice(destination, angle ? pos - 1 : pos)
      if (pos !== -1) {
        pos = skipAt(SPACES_AND_A_LINE_BREAK_AT, s, pos)
        // A title needs whitespace before it.
        if (/[ \t\n\v\f\r]/.test(s[pos - 1])) {
          const quote = s[pos]
          if ((quote === '"' || quote === "'") && noTitleQuote[quote]) {
            // Unclosed title quote cannot close anywhere later in s.
          } else {
            const title = execAt(LINK_TITLE_AT, s, pos)
            if (title !== null) pos += title[0].length
            else if (quote === '"' || quote === "'") noTitleQuote[quote] = true
          }
        }
        pos = skipAt(SPACES_AND_A_LINE_BREAK_AT, s, pos)
        if (s[pos] === ')') {
          end = pos + 1
          destinations.push({ index: destination, text })
        }
      }
    }
    if (end === -1) {
      const label = execAt(LINK_LABEL_AT, s, after)
      const length = label && label[0].length <= 1001 ? label[0].length : 0
      const reference = length > 2 ? label[0] : opener.bracketAfter ? null : s.slice(opener.index, after)
      if (reference !== null && labels.has(normalizeLabel(reference))) end = after + length
    }
    if (end === -1) return after
    resolve('strike', opener.previousDelimiter, null)
    resolve('emphasis', opener.previousDelimiter, null)
    // No link inside a link.
    if (!opener.image) {
      for (let bracket = brackets; bracket !== null; bracket = bracket.previous) {
        if (!bracket.image) {
          if (!bracket.active) break
          bracket.active = false
        }
      }
    }
    return end
  }

  // Every run of backticks, by length, so a code span finds its closing run at once.
  const tickRuns = collectTickRuns(s)
  let pos = 0
  while (pos < s.length) {
    const char = s[pos]
    if (char === '\\') {
      // An escaped backtick is text too, not a quote.
      if (s[pos + 1] === '`') used.add(pos + 1)
      pos += ESCAPABLE_CHAR.test(s[pos + 1] ?? '') || s[pos + 1] === '\n' ? 2 : 1
    }
    else if (char === '`') {
      const ticks = execAt(TICKS_AT, s, pos)[0]
      const open = pos + ticks.length
      const close = nextClosingRun(tickRuns, ticks.length, open)
      // Backticks that open no code span are text, not quotes.
      if (close === -1) for (let at = pos; at < open; at++) used.add(at)
      pos = close === -1 ? open : close + ticks.length
    } else if (char === '*' || char === '_' || char === '~') {
      let end = pos
      while (s[end] === char) end += 1
      const before = s[pos - 1] ?? '\n'
      const after = s[end] ?? '\n'
      const beforeSpace = /^\s/u.test(before)
      const afterSpace = /^\s/u.test(after)
      const beforePunctuation = PUNCTUATION.test(before)
      const afterPunctuation = PUNCTUATION.test(after)
      // With strikethrough, a * or _ run next to a ~ may open or close on that side (micromark attentionMarkers).
      const left = (!afterSpace && (!afterPunctuation || beforeSpace || beforePunctuation)) || (char !== '~' && after === '~')
      const right = (!beforeSpace && (!beforePunctuation || afterSpace || afterPunctuation)) || (char !== '~' && before === '~')
      const size = end - pos
      const kind = char === '~' ? 'strike' : 'emphasis'
      if (!(char === '~' && size > 2)) firstKind ??= kind
      const canOpen = char === '_' ? left && (beforeSpace || beforePunctuation || !right) : left
      const canClose = char === '_' ? right && (afterSpace || afterPunctuation || !left) : right
      // Path syntax comes first, because an agent reads the skill as raw text: a * or _ run
      // right after a / is part of a glob or a name (src/**/x.mjs, dir/_x_/y.sh), and a
      // single ~ that starts a word before a / starts a home path; neither is markup.
      const pathPart = ((char === '*' || char === '_') && s[pos - 1] === '/') || (char === '~' && size === 1 && s[end] === '/' && !PATH_CHARACTER.test(s[pos - 1] ?? ' '))
      if ((canOpen || canClose) && !(char === '~' && size > 2) && !pathPart) {
        const delimiter = { kind, char, start: pos, size, left: size, front: 0, canOpen, canClose, previous: top, next: null }
        if (top === null) head = delimiter
        else top.next = delimiter
        top = delimiter
      }
      pos = end
    } else if (char === '[') {
      addBracket(pos, false)
      pos += 1
    } else if (char === '!' && s[pos + 1] === '[') {
      addBracket(pos + 1, true)
      pos += 2
    } else if (char === ']') pos = closeBracket(pos)
    else if (char === '<') {
      if (pos > lastGt) {
        pos += 1
        continue
      }
      if (s.startsWith('<!--', pos) && !s.startsWith('<!-->', pos) && !s.startsWith('<!--->', pos) && pos > lastCommentEnd) {
        pos += 1
        continue
      }
      if ((s.startsWith('<?', pos) && pos > lastPiEnd) || (s.startsWith('<![CDATA[', pos) && pos > lastCdataEnd)) {
        pos += 1
        continue
      }
      const autolink = execAt(EMAIL_AUTOLINK_AT, s, pos) ?? execAt(AUTOLINK_AT, s, pos)
      if (autolink !== null) autolinks.push({ index: pos + 1, text: autolink[0].slice(1, -1) })
      const html = autolink === null ? execAt(INLINE_HTML_AT, s, pos) : null
      if (html !== null && RAW_HTML_TAG_START.test(html[0])) tags.add(pos)
      pos += (autolink ?? html)?.[0].length ?? 1
    } else pos += 1
  }
  for (const kind of firstKind === 'strike' ? ['strike', 'emphasis'] : ['emphasis', 'strike']) resolve(kind, null, null)
  return { markup: used, destinations, autolinks, tags }
}

const FENCE_OPEN = /^(`{3,}|~{3,})(.*)$/
// A backtick fence's info string holds no backtick (CommonMark 4.5), or the line is no fence.
const openFence = (rest) => {
  const fence = FENCE_OPEN.exec(rest)
  return fence && !(fence[1][0] === '`' && fence[2].includes('`')) ? fence : null
}
const FENCE_CLOSE_AT = /(`{3,}|~{3,}) *$/y
const LIST_MARKER_AT = /(?:[-+*]|(\d{1,9})[.)])(?= |$)/y
const ATX_HEADING = /^#{1,6}(?: |$)/
const SETEXT_UNDERLINE_AT = /(?:=+|-+) *$/y
const THEMATIC_BREAK = /^([-*_])(?: *\1){2,} *$/
const HTML_TAG_START_AT = /<\/?[A-Za-z]/y
// The seven HTML block kinds of CommonMark 4.6: how each starts and how it ends (a
// pattern the line must contain, or null for "ends at a blank line"). The kinds are
// tried in order, so a line that starts kind 1 is never kind 7. The last kind cannot
// interrupt a paragraph.
const HTML_BLOCK_NAMES = 'address|article|aside|base|basefont|blockquote|body|caption|center|col|colgroup|dd|details|dialog|dir|div|dl|dt|fieldset|figcaption|figure|footer|form|frame|frameset|h[1-6]|head|header|hr|html|iframe|legend|li|link|main|menu|menuitem|nav|noframes|ol|optgroup|option|p|param|search|section|summary|table|tbody|td|tfoot|th|thead|title|tr|track|ul'
const HTML_ATTRIBUTE = `\\s+[A-Za-z_:][\\w.:-]*(?:\\s*=\\s*(?:[^\\s"'=<>\`]+|'[^']*'|"[^"]*"))?`
// tagText says whether a line of the block can start an HTML tag: true on <pre> and raw
// HTML blocks (so HTML tags inside <pre> keep their URL attributes checked), 'start'
// only on the opening line of <script>/<style>/<textarea>, and false for comments/PI/etc.
const HTML_BLOCKS = [
  { start: /^<pre(?:[ >]|$)/i, end: /<\/(?:pre|script|style|textarea)>/i, tagText: true },
  { start: /^<(?:script|style|textarea)(?:[ >]|$)/i, end: /<\/(?:pre|script|style|textarea)>/i, tagText: 'start' },
  { start: /^<!--/, end: /-->/, tagText: false },
  { start: /^<\?/, end: /\?>/, tagText: false },
  { start: /^<![A-Za-z]/, end: />/, tagText: false },
  { start: /^<!\[CDATA\[/, end: /\]\]>/, tagText: false },
  { start: new RegExp(`^</?(?:${HTML_BLOCK_NAMES})(?: |/?>|$)`, 'i'), end: null, tagText: true },
  { start: new RegExp(`^(?:<[A-Za-z][A-Za-z0-9-]*(?:${HTML_ATTRIBUTE})*\\s*/?>|</[A-Za-z][A-Za-z0-9-]*\\s*>)\\s*$`, 'i'), end: null, inline: true, tagText: true },
]

/** Lazy O(N) thematic break suffix descriptor so repeated markers on one line stay O(1). */
function computeThematicTail(line) {
  let end = line.length - 1
  while (end >= 0 && line[end] === ' ') end -= 1
  const mark = end >= 0 ? line[end] : ''
  if (mark !== '-' && mark !== '*' && mark !== '_') return { mark: '', stop: line.length, thirdLast: -1 }
  let count = 0
  let thirdLast = -1
  let k = end
  for (; k >= 0; k -= 1) {
    const c = line[k]
    if (c === mark) {
      count += 1
      if (count === 3) thirdLast = k
    } else if (c !== ' ') break
  }
  return { mark, stop: k, thirdLast }
}

/** Records raw HTML tag start offsets on one HTML-block line, keeping tag and comment state across lines. */
function addHtmlLineTags(addTag, index, raw, contentStart, state = { inTag: false, quote: null, afterEq: false, inComment: false }) {
  const slice = raw.slice(contentStart)
  for (let offset = 0; offset < slice.length; offset += 1) {
    if (state.inComment) {
      const end = slice.indexOf('-->', offset)
      if (end === -1) break
      state.inComment = false
      offset = end + 2
      continue
    }
    const char = slice[offset]
    if (state.quote !== null) {
      if (char === state.quote) state.quote = null
    } else if (state.inTag) {
      if (state.afterEq && (char === '"' || char === "'")) {
        state.quote = char
        state.afterEq = false
      } else if (char === '=') {
        state.afterEq = true
      } else if (char === '>') {
        state.inTag = false
        state.afterEq = false
      } else if (char === '<') {
        HTML_TAG_START_AT.lastIndex = offset
        if (HTML_TAG_START_AT.test(slice)) {
          addTag(index, contentStart + offset)
          state.afterEq = false
        }
      } else if (!/\s/.test(char)) {
        state.afterEq = false
      }
    } else if (char === '<') {
      // The text of a comment is no tag; an unterminated comment hides later lines too.
      if (slice.startsWith('<!--', offset)) {
        if (slice.startsWith('<!-->', offset)) offset += 4
        else if (slice.startsWith('<!--->', offset)) offset += 5
        else {
          const end = slice.indexOf('-->', offset + 4)
          if (end === -1) {
            state.inComment = true
            break
          }
          offset = end + 2
        }
      } else {
        HTML_TAG_START_AT.lastIndex = offset
        if (HTML_TAG_START_AT.test(slice)) {
          addTag(index, contentStart + offset)
          state.inTag = true
          state.afterEq = false
        }
      }
    }
  }
}

/** An ATX heading's text without its closing sequence: the #s at its end, alone or after a space or tab, and the blanks around them. */
function withoutClosingSequence(text) {
  const trimmed = trimEndBlanks(text)
  let hashes = trimmed.length
  while (hashes > 0 && trimmed[hashes - 1] === '#') hashes--
  if (hashes === trimmed.length) return text
  const kept = trimEndBlanks(trimmed.slice(0, hashes))
  if (!kept) return ''
  return kept.length === hashes ? text : kept
}

/**
 * How a Markdown text reads as CommonMark 0.31.2 blocks. examples holds the 0-based
 * lines that show an example of another system: the content of a fenced block in a
 * language other than shell, or of an indented code block. definitions holds every
 * link reference definition, links every inline link and image, and autolinks every
 * automatic link, each with the line and raw column where its destination starts and
 * with the text of the destination. tags holds the line and raw column where a raw HTML
 * tag starts, and fences the lines of a fenced block (nonShellFences marks non-shell
 * opening info lines). contentStarts holds, for each line that has content, the raw
 * column where the line's content begins after its container prefixes, and blockIds maps
 * each block line to a unique id per leaf block.
 */
export function readMarkdown(text) {
  const examples = new Set()
  const fences = new Set()
  const nonShellFences = new Set()
  const tags = new Map()
  const contentStarts = new Map()
  const blockIds = new Map()
  let nextBlockId = 1
  const addTag = (index, column) => {
    if (!tags.has(index)) tags.set(index, new Set())
    tags.get(index).add(column)
  }
  const paragraphs = []
  const headings = []
  let containers = []
  let leaf = null
  const firstNonSpace = (line, from) => {
    let at = from
    while (line[at] === ' ') at += 1
    return at
  }
  // A CR, an LF or a CR LF ends a line, as in commonmark.js.
  const rows = text.split(/\r\n|\n|\r/)
  // The empty piece after a final LF is not a line.
  if (text.endsWith('\n')) rows.pop()
  for (const [index, raw] of rows.entries()) {
    const { line, starts } = expandTabs(raw)
    // A paragraph keeps the raw text from the first non-space character on.
    const addToParagraph = (at) => leaf.lines.push({ index, start: starts[at], text: raw.slice(starts[at]) })
    let pos = 0
    let matched = 0
    for (const container of containers) {
      const at = firstNonSpace(line, pos)
      const blank = at >= line.length
      if (container.kind === 'quote') {
        if (blank || at - pos > 3 || line[at] !== '>') break
        pos = line[at + 1] === ' ' ? at + 2 : at + 1
      } else if (blank) {
        // A list item that started empty ends at its first blank line.
        if (!container.hasContent) break
        pos = Math.min(line.length, pos + container.width)
      } else if (at - pos >= container.width) pos += container.width
      else break
      matched += 1
    }
    const allMatched = matched === containers.length
    let at = firstNonSpace(line, pos)
    if (leaf?.kind === 'fence' && allMatched) {
      fences.add(index)
      blockIds.set(index, leaf.blockId)
      const close = at - pos <= 3 ? execAt(FENCE_CLOSE_AT, line, at) : null
      if (close && close[1][0] === leaf.mark[0] && close[1].length >= leaf.mark.length) leaf = null
      else if (!leaf.shell) examples.add(index)
      continue
    }
    if (leaf?.kind === 'code' && allMatched && (at >= line.length || at - pos >= 4)) {
      blockIds.set(index, leaf.blockId)
      // A blank line belongs to the code only when more code follows it.
      if (at >= line.length) leaf.blanks.push(index)
      else {
        for (const blankLine of leaf.blanks) examples.add(blankLine)
        leaf.blanks = []
        examples.add(index)
      }
      continue
    }
    if (leaf?.kind === 'html' && allMatched) {
      blockIds.set(index, leaf.blockId)
      const content = firstNonSpace(line, pos)
      if (content < line.length) {
        contentStarts.set(index, starts[content])
        if (leaf.tagText === true) addHtmlLineTags(addTag, index, raw, starts[content], leaf.htmlState)
      }
      if (leaf.end ? leaf.end.test(line.slice(pos)) : at >= line.length) leaf = null
      continue
    }
    if (leaf?.kind !== 'paragraph') leaf = null
    // Open new containers on what is left of the line.
    const opened = []
    let setext = false
    let thematicTail = null
    const isThematicAt = (col) => {
      const ch = line[col]
      if (ch !== '-' && ch !== '*' && ch !== '_') return false
      if (thematicTail === null) thematicTail = computeThematicTail(line)
      return ch === thematicTail.mark && col > thematicTail.stop && col <= thematicTail.thirdLast
    }
    for (;;) {
      at = firstNonSpace(line, pos)
      if (at - pos >= 4 || at >= line.length) break
      if (opened.length === 0 && allMatched && leaf?.kind === 'paragraph' && execAt(SETEXT_UNDERLINE_AT, line, at) !== null && paragraphDefinitions(leaf).rest !== '') {
        setext = true
        break
      }
      if (line[at] === '>') {
        opened.push({ kind: 'quote' })
        pos = line[at + 1] === ' ' ? at + 2 : at + 1
        continue
      }
      const marker = isThematicAt(at) ? null : execAt(LIST_MARKER_AT, line, at)
      if (!marker) break
      const markerEnd = at + marker[0].length
      const contentAt = firstNonSpace(line, markerEnd)
      const empty = contentAt >= line.length
      // A paragraph is interrupted only by a non-empty item, and an ordered one must start at 1.
      const interrupting = opened.length === 0 && allMatched && leaf?.kind === 'paragraph'
      if (interrupting && (empty || (marker[1] !== undefined && Number(marker[1]) !== 1))) break
      const spaces = empty || contentAt - markerEnd >= 5 ? 1 : contentAt - markerEnd
      opened.push({ kind: 'item', width: markerEnd + spaces - pos, hasContent: !empty })
      pos = empty ? line.length : markerEnd + spaces
    }
    if (setext) {
      // A setext heading underline: the paragraph above it is a heading and ends here.
      blockIds.set(index, leaf.blockId)
      leaf = null
      continue
    }
    at = firstNonSpace(line, pos)
    const blank = at >= line.length
    if (!blank) contentStarts.set(index, starts[at])
    const rest = line.slice(at)
    const html = at - pos <= 3 ? HTML_BLOCKS.find((kind) => kind.start.test(rest)) : undefined
    const fence = at - pos <= 3 ? openFence(rest) : null
    const startsBlock = fence !== null || (at - pos <= 3 && (ATX_HEADING.test(rest) || THEMATIC_BREAK.test(rest) || (html !== undefined && !html.inline)))
    if (opened.length === 0 && !allMatched && leaf?.kind === 'paragraph' && !blank && !startsBlock) {
      // A lazy continuation line: the paragraph goes on and no container closes.
      addToParagraph(at)
      blockIds.set(index, leaf.blockId)
    } else {
      if (opened.length > 0 || !allMatched) leaf = null
      containers = [...containers.slice(0, matched), ...opened]
      if (!blank) for (const container of containers) if (container.kind === 'item') container.hasContent = true
      if (blank) leaf = null
      else if (at - pos >= 4) {
        if (leaf?.kind === 'paragraph') {
          addToParagraph(at)
          blockIds.set(index, leaf.blockId)
        } else {
          leaf = { kind: 'code', blanks: [], blockId: nextBlockId++ }
          examples.add(index)
          blockIds.set(index, leaf.blockId)
        }
      } else if (fence) {
        fences.add(index)
        // A path in the info string is not a language name, so treat it as a plain fence.
        const infoWord = fence[2].trim().split(/\s/)[0]
        const shell = SHELL_FENCES.has(infoWord.toLowerCase()) || infoWord.includes('/')
        if (!shell) nonShellFences.add(index)
        leaf = { kind: 'fence', mark: fence[1], shell, blockId: nextBlockId++ }
        blockIds.set(index, leaf.blockId)
      } else if (html && !(html.inline && leaf?.kind === 'paragraph')) {
        // A raw HTML line holds every tag it names; a script, style or textarea block
        // holds tags only on its opening line, and a comment, PI, declaration or CDATA none.
        const htmlState = { inTag: false, quote: null, afterEq: false, inComment: false }
        if (html.tagText === 'start') {
          if (RAW_HTML_TAG_START.test(rest)) addHtmlLineTags(addTag, index, raw, starts[at], htmlState)
        } else if (html.tagText) addHtmlLineTags(addTag, index, raw, starts[at], htmlState)
        const blockId = nextBlockId++
        blockIds.set(index, blockId)
        leaf = html.end && html.end.test(rest) ? null : { kind: 'html', end: html.end, tagText: html.tagText, htmlState, blockId }
      } else if (ATX_HEADING.test(rest)) {
        // The heading text: after the opening #s and the spaces or tabs after them, without a closing sequence.
        const start = starts[at] + /^#{1,6}(?:[ \t]+|$)/.exec(raw.slice(starts[at]))[0].length
        headings.push({ lines: [{ index, start, text: withoutClosingSequence(raw.slice(start)) }] })
        blockIds.set(index, nextBlockId++)
        leaf = null
      } else if (THEMATIC_BREAK.test(rest)) {
        blockIds.set(index, nextBlockId++)
        leaf = null
      } else if (leaf?.kind === 'paragraph') {
        addToParagraph(at)
        blockIds.set(index, leaf.blockId)
      } else {
        leaf = { kind: 'paragraph', lines: [], blockId: nextBlockId++ }
        paragraphs.push(leaf)
        addToParagraph(at)
        blockIds.set(index, leaf.blockId)
      }
    }
  }
  const read = paragraphs.map((paragraph) => ({ block: paragraph, ...paragraphDefinitions(paragraph) }))
  const definitions = read.flatMap(({ definitions: found }) => found)
  // Inlines are read once every definition is known, as commonmark.js does.
  const labels = new Set(definitions.map(({ label }) => normalizeLabel(label)))
  const markup = new Map()
  const links = []
  const autolinks = []
  for (const { block, rest, restOffset } of [...read, ...headings.map((heading) => ({ block: heading, rest: heading.lines[0].text, restOffset: 0 }))]) {
    const lead = rest.length - rest.trimStart().length
    const inline = readInline(rest.trim(), labels)
    for (const offset of inline.markup) {
      const { line, column } = locate(block, restOffset + lead + offset)
      if (!markup.has(line)) markup.set(line, new Set())
      markup.get(line).add(column)
    }
    for (const { index, text: destination } of inline.destinations) links.push({ ...locate(block, restOffset + lead + index), destination })
    for (const { index, text: destination } of inline.autolinks) autolinks.push({ ...locate(block, restOffset + lead + index), destination })
    for (const offset of inline.tags) {
      const { line, column } = locate(block, restOffset + lead + offset)
      addTag(line, column)
    }
  }
  return { examples, fences, nonShellFences, definitions, markup, links, autolinks, tags, contentStarts, blockIds }
}

/** Whether a script name goes on after position `end` of a quoted path. */
const continuesAfter = (body, end) => end < body.length &&
  (CONTINUES_PATH.test(body[end]) || (body[end] === '.' && CONTINUES_EXTENSION.test(body[end + 1] ?? '')))

/**
 * Where the token that starts at `start` of a quoted span ends, or -1 when it is no
 * script. A spaced path runs to its first script extension, spaces included; any other
 * start ends at a space. A non-script extension or a separator ends the token before it.
 */
function quotedPathEnd(body, start, spaced, allowTick = false, limit = -1) {
  const endBound = limit === -1 ? body.length : Math.min(limit, body.length)
  let at = start
  // A ${NAME} environment variable starts a path, as the plain scan reads it.
  if (at < endBound) {
    const variable = execAt(VAR_AT, body, start)
    if (variable !== null && start + variable[0].length <= endBound) at += variable[0].length
  }
  while (at < endBound) {
    const char = body[at]
    if (QUOTED_DISALLOWED.has(char) && !(allowTick && char === '`')) break
    if (char === '\t' || char === ':' || (char === ' ' && !spaced)) break
    if (char === '.') {
      const run = execAt(EXT_AT, body, at)
      if (run !== null) {
        const end = at + run[0].length
        if (end <= endBound) {
          if (SCRIPT_EXTENSION_SET.has(run[1])) {
            if (!continuesAfter(body, end)) return { end, failAt: at }
          } else if (!continuesAfter(body, end)) return { end: -1, failAt: at }
        }
      }
    }
    at += 1
  }
  // A workspace script under .agents/scripts/ may stand without an extension, as in prose:
  // at any depth, ending in a word char or hyphen, with no trailing punctuation included.
  if (!spaced && at > start && body[start] === '.') {
    const m = execAt(EXTENSIONLESS_AGENTS_SCRIPT_AT, body.slice(0, at), start)
    if (m !== null) {
      const base = m[0].slice(m[0].lastIndexOf('/') + 1)
      if (!/\.[A-Za-z][A-Za-z0-9]*$/.test(base)) return { end: start + m[0].length, failAt: at }
    }
  }
  return { end: -1, failAt: at }
}

/** Precomputes matching opening bracket positions (for `)`, `}`, `]`) on `line` in O(line.length). */
function lineBracketMatches(line) {
  const openForClose = new Map()
  const stacks = { '(': [], '{': [], '[': [] }
  const pair = { ')': '(', '}': '{', ']': '[' }
  for (let i = 0; i < line.length; i += 1) {
    const ch = line[i]
    if (ch === '(' || ch === '{' || ch === '[') stacks[ch].push(i)
    else if (ch === ')' || ch === '}' || ch === ']') {
      const stack = stacks[pair[ch]]
      if (stack.length > 0) openForClose.set(i, stack.pop())
    }
  }
  return openForClose
}

const isEscaped = (line, at) => {
  let slashes = 0
  for (let i = at - 1; i >= 0 && line[i] === '\\'; i -= 1) slashes += 1
  return slashes % 2 === 1
}

/** Start offset of a complete shell expansion ending at exclusive offset `end`, or -1. */
function shellExpansionStart(line, end, openForClose) {
  if (end < 2) return -1
  const last = line[end - 1]
  if (last === '}' || last === ')') {
    const open = openForClose.get(end - 1)
    if (open !== undefined && open > 0 && line[open - 1] === '$' && !isEscaped(line, open - 1)) return open - 1
    return -1
  }
  if (/[0-9@#?!$*-]/.test(last) && line[end - 2] === '$' && !isEscaped(line, end - 2)) return end - 2
  if (/[A-Za-z0-9_]/.test(last)) {
    let at = end - 1
    while (at > 0 && /[A-Za-z0-9_]/.test(line[at - 1])) at -= 1
    if (/[A-Za-z_]/.test(line[at]) && at > 0 && line[at - 1] === '$' && !isEscaped(line, at - 1)) return at - 1
  }
  return -1
}

/**
 * Shared reader of what precedes a slash at `pos` on `line` for both plain and quoted scans:
 * returns true when the slash path has an unknown base (a glob prefix `*`, `?`, `~`, `[...]`,
 * `{...}` or any complete shell expansion, optionally closed by a quote or backtick).
 */
function hasUnknownBaseBefore(line, pos, allowQuoteBefore, openForClose, closedQuotes) {
  if (pos <= 0 || line[pos] !== '/') return false
  const prev = line[pos - 1]
  if (prev === '*' || prev === '~' || prev === '?') return true
  if (prev === ']' || prev === '}') return openForClose.has(pos - 1)
  if (shellExpansionStart(line, pos, openForClose) !== -1) return true
  if (allowQuoteBefore && (prev === '"' || prev === "'" || prev === '`')) {
    const expStart = shellExpansionStart(line, pos - 1, openForClose)
    if (expStart !== -1 && (line[expStart - 1] === prev || closedQuotes.has(`${prev}:${pos - 1}`))) return true
  }
  return false
}

/** Whether `'` at `at` can open a single-quoted span (not preceded by a word char). */
const canOpenSingleQuote = (text, at) => text[at] === "'" && !WORD_CHAR.test(text[at - 1] ?? '')

/** Whether `'` at `at` sits inside a word (medial apostrophe: neither opens nor closes). */
const isMedialApostrophe = (text, at) => text[at] === "'" && WORD_CHAR.test(text[at - 1] ?? '') && WORD_CHAR.test(text[at + 1] ?? '')

/**
 * The span that opens at `at`: where its body opens and ends and where the closing mark
 * ends, or null when it stays open. A backtick run closes only at a run of its own length;
 * word-medial apostrophes neither open nor close a single-quoted span, while word-final
 * apostrophes close an open one; in SKILL.md's front matter a single-quoted YAML scalar
 * escapes an apostrophe by doubling it and a double-quoted scalar escapes `"`.
 */
function quotedSpanEnd(line, at, yaml, tickRuns) {
  const mark = line[at]
  if (mark === '`') return closingBackticks(line, at, tickRuns)
  for (let scan = at + 1; ; ) {
    const close = line.indexOf(mark, scan)
    if (close === -1) return null
    if (yaml && mark === "'" && line[close + 1] === "'") {
      scan = close + 2
      continue
    }
    if (mark === "'" && isMedialApostrophe(line, close)) {
      scan = close + 1
      continue
    }
    if (yaml && mark === '"') {
      let slashes = 0
      for (let i = close - 1; i >= at + 1 && line[i] === '\\'; i -= 1) slashes += 1
      if (slashes % 2 === 1) {
        scan = close + 1
        continue
      }
    }
    return { open: at + 1, close, closeEnd: close + 1 }
  }
}

/** The quoted tokens of the other kinds inside a span body, each as [open, close) offsets. */
function innerQuotes(body, mark) {
  const ranges = []
  const noClose = { '"': false, "'": false }
  for (let at = 0; at < body.length; at += 1) {
    const quote = body[at]
    if ((quote !== '"' && quote !== "'") || quote === mark || noClose[quote]) continue
    if (quote === "'" && !canOpenSingleQuote(body, at)) continue
    let closed = false
    for (let scan = at + 1; scan < body.length; ) {
      const close = body.indexOf(quote, scan)
      if (close === -1) break
      if (quote === "'" && isMedialApostrophe(body, close)) {
        scan = close + 1
        continue
      }
      ranges.push([at, close])
      at = close
      closed = true
      break
    }
    if (!closed) noClose[quote] = true
  }
  return ranges
}

/**
 * Every script path of a quoted or backtick span that holds a path start. The span is
 * read token by token: a token that is no script ends before the next one, and the scan
 * goes on after each matched path, so a later argument that is itself a script is found
 * on its own. URL spans (including query and fragment parts) are skipped as whole tokens.
 */
function quotedScriptPaths(line, yaml = false, urls = [], openForClose = null) {
  const out = []
  const spans = []
  const closedQuotes = new Set()
  const tickRuns = line.includes('`') ? collectTickRuns(line) : null
  const noClose = { '"': false, "'": false }
  let urlIdx = 0
  for (let at = 0; at < line.length; at += 1) {
    const mark = line[at]
    if (mark !== '"' && mark !== "'" && mark !== '`') continue
    if (mark === "'" && !canOpenSingleQuote(line, at)) continue
    if ((mark === '"' || mark === "'") && noClose[mark]) continue
    const span = quotedSpanEnd(line, at, yaml, tickRuns)
    if (span === null) {
      if (mark === '`') while (line[at + 1] === '`') at += 1
      else if (mark === '"' || !(yaml && line[at + 1] === "'")) noClose[mark] = true
      continue
    }
    const { open, close, closeEnd } = span
    spans.push([open, close])
    closedQuotes.add(`${mark}:${close}`)
    const body = line.slice(open, close)
    const inner = innerQuotes(body, mark)
    for (const [qOpen, qClose] of inner) closedQuotes.add(`${body[qOpen]}:${open + qClose}`)
    let innerIdx = 0
    const startFinder = new RegExp(QUOTED_PATH_START.source, 'gu')
    let nextMatch = null
    let nextComputed = false
    const nextPathStart = (from) => {
      if (from > 0 && BOUNDARY_BLOCKER.test(body[from - 1])) {
        const direct = execAt(QUOTED_PATH_START_AT, body, from)
        if (direct !== null) return from
      }
      if (!nextComputed || (nextMatch !== null && nextMatch.index < from)) {
        startFinder.lastIndex = from
        nextMatch = startFinder.exec(body)
        nextComputed = true
      }
      return nextMatch !== null ? nextMatch.index : -1
    }
    let pos = 0
    let noSpacedBefore = -1
    while (pos < body.length) {
      while (pos < body.length && QUOTED_SEPARATOR.has(body[pos])) pos += 1
      if (pos >= body.length) break
      const start = nextPathStart(pos)
      if (start === -1) break
      const lineStart = open + start
      while (urlIdx < urls.length && urls[urlIdx][1] <= lineStart) urlIdx += 1
      if (urlIdx < urls.length && urls[urlIdx][0] <= lineStart && lineStart < urls[urlIdx][1]) {
        pos = Math.min(body.length, urls[urlIdx][1] - open)
        continue
      }
      if (start > pos && body.startsWith('//', start)) {
        pos = start + 2
        while (pos < body.length && !QUOTED_SEPARATOR.has(body[pos])) pos += 1
        continue
      }
      while (innerIdx < inner.length && inner[innerIdx][1] <= start) innerIdx += 1
      const inInner = innerIdx < inner.length && start > inner[innerIdx][0]
      const limit = inInner ? inner[innerIdx][1] : -1
      const allowQuoteBefore = !(start === 0 || (inInner && start === inner[innerIdx][0] + 1))
      if (line[lineStart] === '/' && openForClose !== null && hasUnknownBaseBefore(line, lineStart, allowQuoteBefore, openForClose, closedQuotes)) {
        pos = start
        while (pos < body.length && !QUOTED_SEPARATOR.has(body[pos])) pos += 1
        continue
      }
      const spaced = execAt(SPACED_PATH_START, body, start) !== null
      let result
      if (spaced && start < noSpacedBefore) result = { end: -1, failAt: noSpacedBefore }
      else {
        result = quotedPathEnd(body, start, spaced, mark === '`' && open - at > 1, limit)
        if (result.end === -1 && spaced && result.failAt > noSpacedBefore) noSpacedBefore = result.failAt
      }
      if (result.end === -1) {
        pos = start
        while (pos < body.length && !QUOTED_SEPARATOR.has(body[pos])) pos += 1
        continue
      }
      out.push({ path: body.slice(start, result.end), index: open + start })
      pos = result.end
    }
    at = closeEnd - 1
  }
  return { paths: out, spans, closedQuotes }
}

const PLACEHOLDER_NAME_START = /\p{L}/u
const PLACEHOLDER_NAME_CONT = new RegExp(`[${WORD}-]`, 'u')
const ASCII_NAME_START = /[A-Za-z]/
const ASCII_NAME_CONT = /[A-Za-z0-9-]/
const ATTR_NAME_AT = /[A-Za-z_:][A-Za-z0-9:._-]*/y
const UNQUOTED_VALUE_AT = /[^\s"'=<>`]+/y

/**
 * Parses or resumes an HTML tag in `text`. When `carryState` is null, a fresh tag opens at
 * `start`; otherwise `carryState` resumes an unclosed tag at offset 0 of `text`. When
 * `trackUrlRanges` is true, records abort offsets and URL attribute intervals so a line
 * can be queried in O(log tags) without rescanning earlier lines.
 */
function scanTag(text, start, placeholder = false, trackUrlRanges = false, carryState = null) {
  let at = start
  let name = ''
  let closing = false
  let mode = 'body'
  let pendingAttr = ''
  let quoteChar = ''
  let urlAttr = false
  let srcsetComma = false
  const carried = carryState !== null
  const tagStart = carried ? -1 : start
  if (!carried) {
    if (text[start] !== '<') return null
    at = start + 1
    closing = text[at] === '/'
    if (closing) at += 1
    if (!(placeholder ? PLACEHOLDER_NAME_START : ASCII_NAME_START).test(text[at] ?? '')) return null
    const nameStart = at
    const nameChar = placeholder ? PLACEHOLDER_NAME_CONT : ASCII_NAME_CONT
    while (nameChar.test(text[at] ?? '')) at += 1
    if (at < text.length && !/[\s/>]/.test(text[at])) return null
    name = text.slice(nameStart, at)
  } else {
    ({ name, closing, mode, pendingAttr, quoteChar, urlAttr, srcsetComma } = carryState)
  }
  const urlRanges = trackUrlRanges ? [] : null
  const done = (end, selfClosing) => ({
    start: tagStart,
    end,
    text: carried || trackUrlRanges ? '' : text.slice(start, end),
    name,
    closing,
    selfClosing,
    closed: true,
    abortAt: -1,
    urlAttr,
    urlRanges,
    carryState: null,
  })
  const carryOut = (nextMode, nextAttr, nextQuote, nextUrl, nextComma) => ({
    start: tagStart,
    end: Infinity,
    text: '',
    name,
    closing,
    selfClosing: false,
    closed: false,
    abortAt: -1,
    urlAttr: nextUrl,
    urlRanges,
    carryState: { name, closing, mode: nextMode, pendingAttr: nextAttr, quoteChar: nextQuote, urlAttr: nextUrl, srcsetComma: nextComma },
  })
  const readQuoted = (attrName, quote, isCarriedQuote, initialComma) => {
    const url = URL_ATTRIBUTES.has(attrName)
    const valueStart = isCarriedQuote ? -1 : at + 1
    const scanFrom = isCarriedQuote ? at : at + 1
    const closeQuote = text.indexOf(quote, scanFrom)
    if (closeQuote === -1) {
      if (url && trackUrlRanges) urlRanges.push({ attr: attrName, quoted: true, valueStart, valueEnd: Infinity, commaBeforeStart: initialComma })
      let nextComma = initialComma
      if (attrName === 'srcset') {
        let k = text.length - 1
        while (k >= scanFrom && /\s/.test(text[k])) k -= 1
        if (k >= scanFrom) nextComma = text[k] === ','
      }
      return { closedQuote: false, nextComma }
    }
    if (url && trackUrlRanges) urlRanges.push({ attr: attrName, quoted: true, valueStart, valueEnd: closeQuote, commaBeforeStart: initialComma })
    at = closeQuote + 1
    return { closedQuote: true, nextComma: false }
  }
  const readValue = (attrName) => {
    const url = URL_ATTRIBUTES.has(attrName)
    while (at < text.length && /\s/.test(text[at])) at += 1
    if (at >= text.length) return carryOut('afterEquals', attrName, '', url, false)
    const quote = text[at]
    if (quote === '"' || quote === "'") {
      const { closedQuote, nextComma } = readQuoted(attrName, quote, false, false)
      if (!closedQuote) return carryOut('quote', attrName, quote, url, nextComma)
      return null
    }
    const valueStart = at
    const value = execAt(UNQUOTED_VALUE_AT, text, at)
    if (value === null) {
      if (url && trackUrlRanges) urlRanges.push({ attr: attrName, quoted: false, valueStart, valueEnd: Infinity, commaBeforeStart: false })
      urlAttr = url
      return 'stop'
    }
    at += value[0].length
    if (url && trackUrlRanges) urlRanges.push({ attr: attrName, quoted: false, valueStart, valueEnd: at, commaBeforeStart: false })
    if (at >= text.length) {
      urlAttr = url
      return 'stop'
    }
    return null
  }
  if (carried && mode === 'quote') {
    const { closedQuote, nextComma } = readQuoted(pendingAttr, quoteChar, true, srcsetComma)
    if (!closedQuote) return carryOut('quote', pendingAttr, quoteChar, URL_ATTRIBUTES.has(pendingAttr), nextComma)
    mode = 'body'
    pendingAttr = ''
    quoteChar = ''
    srcsetComma = false
  }
  if (carried && mode === 'afterEquals') {
    const res = readValue(pendingAttr)
    if (res === 'stop') return carryOut('body', '', '', urlAttr, false)
    if (res !== null) return res
    mode = 'body'
    pendingAttr = ''
  }
  if (carried && mode === 'afterAttr') {
    while (at < text.length && /\s/.test(text[at])) at += 1
    if (at >= text.length) return carryOut('afterAttr', pendingAttr, '', false, false)
    if (text[at] === '=') {
      at += 1
      const res = readValue(pendingAttr)
      if (res === 'stop') return carryOut('body', '', '', urlAttr, false)
      if (res !== null) return res
    }
    mode = 'body'
    pendingAttr = ''
  }
  for (;;) {
    while (at < text.length && /\s/.test(text[at])) at += 1
    if (at >= text.length) break
    const char = text[at]
    if (char === '>') return done(at + 1, at > 0 && text[at - 1] === '/')
    if (char === '<') {
      return trackUrlRanges ? { start: tagStart, end: at, text: '', name, closing, selfClosing: false, closed: false, abortAt: at, urlAttr: false, urlRanges, carryState: null } : null
    }
    if (char === '/') {
      if (text[at + 1] === '>') return done(at + 2, true)
      at += 1
      continue
    }
    const attribute = execAt(ATTR_NAME_AT, text, at)
    if (attribute === null) {
      at += 1
      continue
    }
    at += attribute[0].length
    while (at < text.length && /\s/.test(text[at])) at += 1
    if (at >= text.length) return carryOut('afterAttr', attribute[0].toLowerCase(), '', false, false)
    if (text[at] !== '=') continue
    at += 1
    const res = readValue(attribute[0].toLowerCase())
    if (res === 'stop') break
    if (res !== null) return res
  }
  return carryOut('body', '', '', urlAttr, false)
}

/** Precomputes raw HTML tag spans and incremental carry state for one line in O(line.length). */
function buildTagContext(carriedTag, segment, tagStarts, trim) {
  if (carriedTag === null && tagStarts.size === 0) {
    return { carryClosedTag: null, isWebUrlAttr: () => false, carriedOut: null }
  }
  const tagInfos = []
  let carryClosedTag = null
  if (carriedTag !== null) {
    const info = scanTag(segment, 0, false, true, carriedTag)
    tagInfos.push(info)
    if (info.closed) carryClosedTag = info
  }
  const sorted = [...tagStarts].filter((column) => column >= trim).sort((a, b) => a - b)
  for (const column of sorted) {
    const info = scanTag(segment, column - trim, false, true, null)
    if (info !== null) tagInfos.push(info)
  }
  let carriedOut = null
  if (segment.trim() !== '') {
    for (let i = tagInfos.length - 1; i >= 0; i -= 1) {
      if (tagInfos[i].abortAt === -1) {
        if (!tagInfos[i].closed) carriedOut = tagInfos[i].carryState
        break
      }
    }
  }
  const isWebUrlAttr = (matchIndex) => {
    const p = matchIndex
    let lo = 0
    let hi = tagInfos.length - 1
    let idx = -1
    while (lo <= hi) {
      const mid = (lo + hi) >> 1
      if (tagInfos[mid].start < p) {
        idx = mid
        lo = mid + 1
      } else hi = mid - 1
    }
    while (idx >= 0 && tagInfos[idx].abortAt !== -1 && p > tagInfos[idx].abortAt) idx -= 1
    if (idx < 0) return false
    const info = tagInfos[idx]
    if (info.closed && p >= info.end) return false
    const ranges = info.urlRanges
    let rLo = 0
    let rHi = ranges.length - 1
    let rIdx = -1
    while (rLo <= rHi) {
      const mid = (rLo + rHi) >> 1
      if (ranges[mid].valueStart <= p) {
        rIdx = mid
        rLo = mid + 1
      } else rHi = mid - 1
    }
    if (rIdx < 0) return false
    const r = ranges[rIdx]
    if (p > r.valueEnd) return false
    if (r.attr !== 'srcset') return p === r.valueStart
    if (p === r.valueStart) return true
    if (!r.quoted) return false
    let k = p - 1
    const stop = Math.max(0, r.valueStart)
    while (k >= stop && /\s/.test(segment[k])) k -= 1
    if (k < stop) return r.valueStart < 0 && r.commaBeforeStart
    return segment[k] === ','
  }
  return { carryClosedTag, isWebUrlAttr, carriedOut }
}

const PLACEHOLDER_START = /<\/?\p{L}/gu

/** Maps every end offset where a closed tag or placeholder ends to its last valid tag. */
function collectEndedTags(segment, carryClosedTag = null) {
  const endedMap = new Map()
  if (carryClosedTag !== null && carryClosedTag.closed) endedMap.set(carryClosedTag.end, carryClosedTag)
  for (const m of segment.matchAll(PLACEHOLDER_START)) {
    const tag = scanTag(segment, m.index, true, false, null)
    if (tag !== null && tag.closed) endedMap.set(tag.end, tag)
  }
  return endedMap
}

const RAW_CLOSE_TAG_AT = /<\/([A-Za-z][A-Za-z0-9-]*)(?:\s*>|\s*$)/iy
const PLACEHOLDER_CLOSE_TAGS = new RegExp(`</([${WORD}-]+)\\s*>`, 'giu')

function rawClosingTagNameAt(lines, lineIndex, col) {
  const line = lines[lineIndex]
  const match = execAt(RAW_CLOSE_TAG_AT, line, col)
  if (match === null) return null
  if (match[0].endsWith('>')) return match[1].toLowerCase()
  for (let at = lineIndex + 1; at < lines.length; at += 1) {
    if (/^\s*$/.test(lines[at])) continue
    if (/^\s*>/.test(lines[at])) return match[1].toLowerCase()
    break
  }
  return null
}

function rawLineLastCloses(lines, lineIndex, tags) {
  const lastClose = new Map()
  const lineTags = tags.get(lineIndex)
  if (lineTags) {
    for (const col of lineTags) {
      const closeName = rawClosingTagNameAt(lines, lineIndex, col)
      if (closeName !== null) lastClose.set(closeName, Math.max(lastClose.get(closeName) ?? -1, col))
    }
  }
  return lastClose
}

function plainLineLastCloses(segment) {
  const lastClose = new Map()
  PLACEHOLDER_CLOSE_TAGS.lastIndex = 0
  for (let m; (m = PLACEHOLDER_CLOSE_TAGS.exec(segment)) !== null; ) {
    lastClose.set(m[1].toLowerCase(), m.index)
  }
  return lastClose
}

/**
 * Whether a custom element closes on a later line of the same block: up to where
 * readMarkdown starts a new block (or a blank line in frontmatter or non-Markdown).
 * Precomputes the block's last closing-tag line per element name once in `cache` so
 * repeated queries stay linear. In a Markdown body, only raw HTML closing tags count.
 */
function closedLater(lines, index, name, { examples, fences, blockIds, isMarkdown, shift, frontmatter, tags }, cache) {
  if (index >= cache.blockEnd) {
    const isMdBody = isMarkdown && (!frontmatter || index >= shift)
    const blockId = isMdBody ? blockIds.get(index) : undefined
    const lastClose = new Map()
    let at = index + 1
    for (; at < lines.length; at += 1) {
      if (examples.has(at) || fences.has(at) || lines[at].trim() === '') break
      if (frontmatter && (at >= shift) !== (index >= shift)) break
      if (isMdBody && (blockId === undefined || blockIds.get(at) !== blockId)) break
      if (isMdBody) {
        const lineTags = tags.get(at)
        if (lineTags) {
          for (const col of lineTags) {
            const closeName = rawClosingTagNameAt(lines, at, col)
            if (closeName !== null) lastClose.set(closeName, at)
          }
        }
      } else {
        PLACEHOLDER_CLOSE_TAGS.lastIndex = 0
        for (let m; (m = PLACEHOLDER_CLOSE_TAGS.exec(lines[at])) !== null; ) {
          lastClose.set(m[1].toLowerCase(), at)
        }
      }
    }
    cache.blockEnd = at
    cache.lastClose = lastClose
  }
  return (cache.lastClose.get(name) ?? -1) > index
}

/** Finds all `scheme://...` and protocol-relative `//...` URL intervals on `line` in O(line.length). */
function urlSpans(line) {
  if (!line.includes('//')) return []
  const urls = []
  for (const m of line.matchAll(URL_TOKEN)) {
    const tStart = m.index
    const tok = m[0]
    const tEnd = tStart + tok.length
    let search = 0
    while (search < tok.length) {
      const idx = tok.indexOf('//', search)
      if (idx === -1) break
      if (idx >= 2 && tok[idx - 1] === ':') {
        let s = idx - 2
        while (s > 0 && /[A-Za-z0-9+.-]/.test(tok[s - 1])) s -= 1
        if (/[A-Za-z]/.test(tok[s]) && (tStart + s === 0 || !BOUNDARY_BLOCKER.test(line[tStart + s - 1]))) {
          urls.push([tStart + s, tEnd])
          break
        }
      }
      const next = tok[idx + 2]
      if (next !== undefined && !',;&/'.includes(next) && (tStart + idx === 0 || !BOUNDARY_BLOCKER.test(line[tStart + idx - 1]))) {
        urls.push([tStart + idx, tEnd])
        break
      }
      search = idx + 2
    }
  }
  return urls
}

/** Scans plain tokens on `line` (outside `spans` and `urls`) in O(line.length) without rescanning failed starts. */
function plainScriptPaths(line, spans, urls, openForClose, closedQuotes) {
  const found = []
  let spanIdx = 0
  let urlIdx = 0
  for (const m of line.matchAll(PLAIN_TOKEN)) {
    const tStart = m.index
    const tEnd = tStart + m[0].length
    while (spanIdx < spans.length && spans[spanIdx][1] <= tStart) spanIdx += 1
    if (spanIdx < spans.length && spans[spanIdx][0] <= tStart && tEnd <= spans[spanIdx][1]) continue
    let segStart = tStart
    while (segStart < tEnd) {
      while (urlIdx < urls.length && urls[urlIdx][1] <= segStart) urlIdx += 1
      let segEnd = tEnd
      if (urlIdx < urls.length && urls[urlIdx][0] < segEnd) {
        if (urls[urlIdx][0] <= segStart) {
          segStart = urls[urlIdx][1]
          continue
        }
        segEnd = urls[urlIdx][0]
      }
      const sub = line.slice(segStart, segEnd)
      TOKEN_EXT_SCAN.lastIndex = 0
      let lastExt = null
      for (let em; (em = TOKEN_EXT_SCAN.exec(sub)) !== null; ) lastExt = em
      let afterExt = segStart
      if (lastExt !== null) {
        const lastExtDot = segStart + lastExt.index
        const lastExtEnd = lastExtDot + lastExt[0].length
        for (let i = segStart; i < lastExtDot; i += 1) {
          if (i > 0 && BOUNDARY_BLOCKER.test(line[i - 1])) continue
          const startMatch = execAt(PATH_START_AT, line, i) ?? execAt(AGENT_PATH_START_AT, line, i)
          if (startMatch === null || i + startMatch[0].length > lastExtDot) continue
          if (line[i] === '/' && hasUnknownBaseBefore(line, i, true, openForClose, closedQuotes)) continue
          found.push({ path: line.slice(i, lastExtEnd), index: i })
          afterExt = lastExtEnd
          break
        }
      }
      if (afterExt < segEnd && line.slice(afterExt, segEnd).includes('.agents/scripts/')) {
        const tail = line.slice(afterExt, segEnd)
        TOKEN_EXTLESS_END_SCAN.lastIndex = 0
        let lastEnd = -1
        for (let em; (em = TOKEN_EXTLESS_END_SCAN.exec(tail)) !== null; ) lastEnd = afterExt + em.index + 1
        if (lastEnd !== -1) {
          for (let i = afterExt; i < lastEnd; i += 1) {
            if (i > 0 && BOUNDARY_BLOCKER.test(line[i - 1])) continue
            if (!line.startsWith('.agents/scripts/', i)) continue
            const em = execAt(EXTENSIONLESS_AGENTS_SCRIPT_AT, line.slice(0, lastEnd), i)
            if (em === null) continue
            const base = em[0].slice(em[0].lastIndexOf('/') + 1)
            if (!/\.[A-Za-z][A-Za-z0-9]*$/.test(base)) found.push({ path: em[0], index: i })
            break
          }
        }
      }
      segStart = urlIdx < urls.length && urls[urlIdx][0] === segEnd ? urls[urlIdx][1] : segEnd
    }
  }
  return found
}

/** Every script path a line names, with its offset in the line. */
function scriptPaths(line, yaml) {
  const urls = urlSpans(line)
  const openForClose = /[)\]}]/.test(line) ? lineBracketMatches(line) : new Map()
  const { paths: quoted, spans, closedQuotes } = quotedScriptPaths(line, yaml, urls, openForClose)
  const found = plainScriptPaths(line, spans, urls, openForClose, closedQuotes)
  return [...found, ...quoted]
}

/** The nearest folder at or above dir that holds a .agents folder: the workspace root. */
function workspaceRoot(dir) {
  for (let current = resolve(dir); ; current = dirname(current)) {
    if (existsSync(join(current, '.agents'))) return current
    if (dirname(current) === current) return null
  }
}

/** Whether a script path named in file f of the skill points outside the skill folder. */
function leavesSkill(skillDir, f, path) {
  const home = path.match(/^(?:~|\$HOME|\$\{HOME\})(?=\/)/)
  // Any other variable is an unknown base, like a placeholder.
  if (!home && path.startsWith('$')) return false
  const workspacePath = /^\.(?:agents|claude)\//.test(path)
  const root = workspacePath ? workspaceRoot(skillDir) : null
  // .agents and .claude also exist in other repositories, so a workspace path counts
  // only when it names a file that exists in this workspace.
  if (workspacePath && (root === null || !existsSync(resolve(root, path)))) return false
  // Any other path is absolute, or relative to the file that names it.
  const target = home ? join(homedir(), path.slice(home[0].length)) : workspacePath ? resolve(root, path) : isAbsolute(path) ? path : resolve(skillDir, dirname(f), path)
  // On Windows, relative() returns an absolute path for a target on another drive.
  const outside = (from, to) => {
    const rel = relative(from, to)
    return rel === '..' || rel.startsWith(`..${sep}`) || isAbsolute(rel)
  }
  if (!outside(resolve(skillDir), target)) return false
  // A folder link can name the skill under another path (.claude/skills -> ../.agents/skills),
  // so a path that leaves the skill as written counts only when its real folder does too.
  const realSkill = realOrNull(skillDir)
  const realFolder = realOrNull(dirname(target))
  return realSkill === null || realFolder === null || outside(realSkill, join(realFolder, basename(target)))
}

/** The skill folders a path names: itself when it holds a SKILL.md, else every folder under it that does. */
export function findSkills(path) {
  if (existsSync(join(path, 'SKILL.md'))) return [path]
  const out = []
  const seen = new Set([realOrNull(path)])
  const walk = (dir) => {
    for (const name of readdirSync(dir).sort()) {
      if (name.startsWith('.') || SKIP_DIRS.has(name)) continue
      const p = join(dir, name)
      const real = realOrNull(p)
      if (real === null || seen.has(real)) continue
      let st
      try { st = statSync(p) } catch { continue }
      if (!st.isDirectory()) continue
      seen.add(real)
      if (existsSync(join(p, 'SKILL.md'))) out.push(p)
      // A symlinked folder is followed only when it is itself a skill: a link
      // to a group or to an outside tree is not walked.
      else if (!lstatSync(p).isSymbolicLink()) walk(p)
    }
  }
  walk(path)
  return out
}

/** Lint a path; the report the CLI prints. */
export function lintPath(path) {
  const skills = findSkills(path)
  const findings = skills.flatMap((s) => lintSkill(s))
  return { path, skills_checked: skills.length, findings, ok: findings.length === 0 }
}

export function formatHuman(report) {
  const lines = report.findings.map((f) => `${relative(process.cwd(), join(f.skill, f.file)) || f.file}: [${f.rule}] ${f.message}`)
  lines.push(`skill-lint: ${report.skills_checked} skill(s) checked, ${report.findings.length} finding(s)`)
  return lines.join('\n')
}

const USAGE = 'usage: node scripts/skill-lint.mjs <skill-dir | root-dir> [--json] [--help]\n'

export function main(argv) {
  if (argv.includes('-h') || argv.includes('--help')) {
    process.stdout.write(USAGE)
    return 0
  }
  const args = argv.filter((a) => a !== '--json')
  const asJson = argv.includes('--json')
  if (args.length !== 1) {
    process.stderr.write(USAGE)
    return 2
  }
  const target = resolve(args[0])
  if (!existsSync(target) || !statSync(target).isDirectory()) {
    process.stderr.write(`skill-lint: not a directory: ${args[0]}\n`)
    return 2
  }
  let report
  try {
    report = lintPath(target)
  } catch (e) {
    process.stderr.write(`skill-lint: could not read ${args[0]}: ${e instanceof Error ? e.message : e}\n`)
    return 2
  }
  process.stdout.write((asJson ? JSON.stringify(report, null, 2) : formatHuman(report)) + '\n')
  return report.ok ? 0 : 1
}

// Compare real paths because Node resolves symlinks on import.meta.url while process.argv[1] keeps the typed path, and a path that cannot be resolved is not the entry script.
let isEntry = false
if (process.argv[1]) {
  try { isEntry = realpathSync(fileURLToPath(import.meta.url)) === realpathSync(process.argv[1]) } catch {}
}
if (isEntry) process.exitCode = main(process.argv.slice(2))
