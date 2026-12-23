---
name: outside-script
description: Runs scripts from inside and outside the skill, such as /opt/tools/frontmatter.sh.
---
# Outside script

- Inside: [run](scripts/run.sh), `node scripts/check.mjs`, `node ./scripts/check.mjs`
- Home: `node ~/projects/mi/tools/lint.mjs <dir>`
- Workspace scripts: `.agents/scripts/fixture-tool.sh`
- Climbing out: `node ../../tools/lint.mjs`
- Absolute: `/opt/tools/lint.sh`
- Not a script: `~/projects/mi/README.md` and `#!/usr/bin/env node`
- Ends a sentence: the helper lives at /opt/tools/check.py.
- Closes a tag: <code>~/tools/run.sh</code>
- Another extension after it is not a script: `/opt/tools/lint.sh.bak`
- Web paths: [the app](/static/app.js) and `<script src="/static/app.js"></script>`
- Placeholder: `bash <skill-folder>/scripts/run.sh` and <code>/opt/tools/x.sh</code>

```dockerfile
COPY /entrypoint.sh /usr/local/bin/
```

```bash
node ~/tools/lint.mjs
```

```
/opt/tools/lint.sh
```

[app]: /static/app.js
See [space]( /static/space.js) and <code>/opt/tools/y.sh</code> and `<repo>/scripts/build.sh`.

> ```dockerfile
> COPY /entrypoint.sh /usr/local/bin/
> ```

Indented example:

    node /opt/tools/example.mjs

- A list item

    node /opt/tools/listed.mjs

- Workspace scripts: `node .agents/skills/other/scripts/x.mjs` and `.claude/hooks/x.mjs`
- Another repository's path: `.agents/guides/scripts/with-postgres.ts`
- Home variables: `$HOME/tools/h.mjs` and `${HOME}/tools/h.mjs`
- HTML link: <a href="/static/app.js">app</a>
- Step one:

  Then inspect:

    node /opt/tools/prose-after-paragraph.mjs

- Step two:

      node /opt/tools/code-inside-list.mjs

Example of a fenced block in an indented block:

    ```sh
    node /opt/tools/fenced-inside-indent.mjs
    ```

Joined paths: ./scripts/run.sh,../outside/lost.mjs and /opt/tools/keep.sh;/opt/tools/next.sh
Emphasis: **/opt/tools/bold.sh**, __/opt/tools/under.sh__, ~~/opt/tools/strike.sh~~ and note:/opt/tools/colon.sh
Not emphasis: a glob **/scripts/*.mjs and a URL https://example.com/static/app.js
HTML elements: <div>/opt/tools/div.sh</div>, <my-component>/opt/tools/custom.sh</my-component> and <br>/opt/tools/br.sh
Attributes: <img data-src="/opt/tools/data.sh"> and <form action="/submit.sh"></form>
Quoted with a space: "/opt/my tools/spaced.sh"
Relative climbing: scripts/../../outside/climb.sh, but scripts/../scripts/run.sh stays inside

    > /opt/tools/quoted-example.sh

Blockquoted code:

>     node /opt/tools/quote-code.mjs

> >     node /opt/tools/nested-quote-code.mjs

> node /opt/tools/quote-prose.mjs

Variables: $TOOLS/lint.sh, ${TOOLS}/lint.sh and "${TOOLS}/my tools/gen.sh"
Home globs: ~/tools/*.mjs and ~/tools/x?.sh
Overlapping quote: "/opt/a.sh b.sh"
Windows: C:\tools\lint.sh and ..\tools\lint.sh
CSS: <div style="background:url(/opt/tools/style.sh)">

[^1]: /opt/tools/footnote.sh

Quotes: "/opt/a's tools/x.sh" and '/opt/my "tools"/y.sh'
Backtick: `/opt/my tools/z.sh --flag`

- Item before a fence
```sh
echo hi
```

    node /opt/tools/after-fence.mjs

- Item before a heading
# Heading

    node /opt/tools/after-heading.mjs

* * *

    node /opt/tools/after-break.mjs

See [app](</static/app.js>) now

[app2]: </static/app.js>

> [app3]: /static/app.js

<img srcset="/static/a/app.js 1x, /static/b/app.mjs 2x">

A <code>/opt/tools/unclosed-code.sh annotation and <my-icon/>/opt/tools/self-closing.sh

See //cdn.example.com/app.js now

Look [x](scripts/run.sh "/opt/tools/title.sh") now

<img src=" /static/app.js">

## Heading
    node /opt/tools/code-after-heading.mjs

- 
      node /opt/tools/empty-item-code.mjs

- >     node /opt/tools/quote-in-item.mjs

- ```dockerfile
  COPY /opt/tools/item-docker.sh /x
  ```

-     node /opt/tools/marker-code.mjs

<div>
    node /opt/tools/in-html-block.mjs

</div>

Verification
============
    node /opt/tools/setext-code.mjs

> Inside a quote
> --------------
>     node /opt/tools/setext-quote.mjs

[q]: scripts/run.sh
=
    node /opt/tools/after-definition.mjs

Quoted with a flag: "/opt/my tools/flag.sh --flag"

[junk]: /opt/tools/def-junk.sh junk

[open]: /opt/tools/def-unterminated.sh "unterminated

[tj]: /opt/tools/def-title-junk.sh "t" junk

[tab]:	/opt/tools/def-tab.sh

[next]:
/static/next-line.js

A paragraph line
[late]: /static/late.js

[esc]: /x "t\"x"
=
    node /opt/tools/after-escaped-definition.mjs

<pre/>
=
    node /opt/tools/after-pre.mjs

> quote
```js `
>     node /opt/tools/lazy-fence.mjs

**Run**/opt/tools/after-strong.sh

*_Run_*/opt/tools/after-mixed.sh

*_/opt/tools/in-mixed.sh_*

**_/opt/tools/in-strong-mixed.sh_**

~~*/opt/tools/in-strike.sh*~~

~~strike~~/opt/tools/after-strike.sh

_Run_/opt/tools/after-underscore.sh

Strong over two lines: **Run
this**/opt/tools/after-two-lines.sh

x **/opt/tools/partly-used.sh*

**a** b**/glob/used-opener.mjs

Code keeps its marks: `**/opt/tools/in-code.sh**`

Escaped: \*\*Run\*\*/opt/tools/escaped.sh

snake_case_/opt/tools/intraword.sh and /opt/tools/name.sh_

A single tilde before a slash is a home path: ~/tools/home.sh~

Three tildes are text: ~~~/opt/tools/three.sh

café/scripts/inside.sh and café/scripts/decomposed.sh and /opt/tools/x.shé here

rész/../../outside.sh

[runner](../outside/run.sh)

[home]: ~/tools/run.sh

<a href="../z.sh">z</a>

See <https://example.com>/opt/tools/after-autolink.sh

Not a link: ](/opt/tools/not-a-link.sh

Open ticks: ``/opt/tools/ticks a.sh and ~/tools/tick.sh`

Globs: src/**/a.mjs and lib/**/b.mjs

Globs: tools/*/run.sh, tools/*/build.sh

A name: dir/_private_/x.sh

(~/tools/a.sh) and (~/tools/b.sh)

| src/**/a.mjs | lib/**/b.mjs |

A file URL: [a](file:/opt/tools/file-url.sh)

Not an attribute: ésrc="/opt/tools/not-attribute.sh"

```bash
**/opt/tools/in-shell.sh**
/opt/tools/name-end.sh_
```

The value src="/opt/x.sh" is set
`src="/opt/y.sh"`
<img src="/opt/z.sh">

<img
src="/static/app.js">

<img srcset="/static/a.js 1x,
/static/b.js 2x">

<!-- run /opt/h/comment.sh -->

<pre>
/opt/h/pre.sh
</pre>

<style>
a { background: url(/opt/h/style.sh) }
</style>

Run "/opt/tools/build.sh scripts/build.sh" now
"/opt/a.sh /opt/b.sh"
'/opt/a.sh /opt/b.sh'
`/opt/a.sh /opt/b.sh`

<img

src="/opt/tools/after-blank.js">

Quoted separators: "./scripts/doc.md && /opt/tools/after-and.sh", "./scripts/doc.md; /opt/tools/after-semi.sh", "./scripts/doc.md, /opt/tools/after-comma.sh" and "./scripts/doc.md | /opt/tools/after-bar.sh"

Quoted non-scripts: "$TOOLS/a.md /opt/tools/after-var.sh" and `//cdn.example.com/a.md /opt/tools/after-proto.sh`

A non-script first: "/opt/a.md /opt/tools/after-ext.sh"

Later spaced: "/opt/tools/first.sh /opt/my tools/second.sh"

Punctuation after a spaced path: "/opt/my tools/punct.sh; echo hi"

Spaces: "/opt/my  tools/two.sh" and "/opt/my /x/b.sh"

Workspace quoted: ".agents/scripts/fixture-tool.sh", ".claude/hooks/x.mjs" and ".agents/my scripts/spaced.sh"

It's '/opt/my tools/apostrophe.sh' now

Three in a span: "/opt/tools/one.sh /opt/tools/two2.sh /opt/tools/three3.sh"

A spaced later path: "/opt/tools/build2.sh /opt/my tools/keep2.sh"

Quoted starts: "~/my tools/outside-home.sh", "./x/../../my tools/outside-dot.sh" and "../my tools/outside-up.sh"

Home with a space: "$HOME/my tools/home-space.sh"

Extensionless workspace quoted: ".agents/scripts/fixture-no-ext"

Double-backtick span: ``/opt/tools/double-tick.sh``

HTML quoted values: <img alt="a < b" src="/static/lt.js"> and <img alt="a > b" src="/static/gt.js">

<img alt="a <
b" src="/static/multi.js">

<img src="/static/open.js"
class="x">

A code span tag: `<img src="/opt/tools/code-tag.sh">`

<!-- <img
src="/opt/tools/comment-attr.sh" -->

```dockerfile
<img
```
src="/opt/tools/after-docker.sh"

A fence breaks the tag:
<img
```sh
echo ok
```
src="/opt/tools/after-fence-tag.sh"

An indented example breaks the tag:

    <img

src="/opt/tools/after-indented-tag.sh"

Quoted equals: "CMD=/opt/my tools/cmd.sh"
Quoted colon: "note:/opt/my tools/note.sh"
Quoted single: 'CMD=/opt/my tools/single.sh'
Quoted backtick: `CMD=/opt/my tools/tick.sh`
No path after = or : in a span: "CMD=x.md" and "key:value"
Quoted no space: "CMD=/opt/tools/nospace.sh"
Quoted inside another: "run '/opt/my tools/inner.sh'"
Quoted url: "site://example.com/app.js /opt/my tools/url.sh"

Prefix double equals: "=/opt/my tools/double-equals.sh"
Prefix double colon: ":/opt/my tools/double-colon.sh"
Prefix double plus: "+/opt/my tools/double-plus.sh"
Prefix double at: "@/opt/my tools/double-at.sh"
Prefix double paren: "(/opt/my tools/double-paren.sh"
Prefix double bracket: "[/opt/my tools/double-bracket.sh"
Prefix double brace: "{/opt/my tools/double-brace.sh"
Prefix double comma: ",/opt/my tools/double-comma.sh"
Prefix double semi: ";/opt/my tools/double-semi.sh"
Prefix double pipe: "|/opt/my tools/double-pipe.sh"
Prefix double and: "&/opt/my tools/double-and.sh"
Prefix double bang: "!/opt/my tools/double-bang.sh"
Prefix double hash: "#/opt/my tools/double-hash.sh"
Prefix double percent: "%/opt/my tools/double-percent.sh"
Prefix double caret: "^/opt/my tools/double-caret.sh"
Prefix double gt: ">/opt/my tools/double-gt.sh"
Prefix double guillemet: "«/opt/my tools/double-guillemet.sh"
Prefix single equals: '=/opt/my tools/single-equals.sh'
Prefix single colon: ':/opt/my tools/single-colon.sh'
Prefix single plus: '+/opt/my tools/single-plus.sh'
Prefix single at: '@/opt/my tools/single-at.sh'
Prefix single paren: '(/opt/my tools/single-paren.sh'
Prefix single bracket: '[/opt/my tools/single-bracket.sh'
Prefix single brace: '{/opt/my tools/single-brace.sh'
Prefix single comma: ',/opt/my tools/single-comma.sh'
Prefix single semi: ';/opt/my tools/single-semi.sh'
Prefix single pipe: '|/opt/my tools/single-pipe.sh'
Prefix single and: '&/opt/my tools/single-and.sh'
Prefix single bang: '!/opt/my tools/single-bang.sh'
Prefix single hash: '#/opt/my tools/single-hash.sh'
Prefix single percent: '%/opt/my tools/single-percent.sh'
Prefix single caret: '^/opt/my tools/single-caret.sh'
Prefix single gt: '>/opt/my tools/single-gt.sh'
Prefix single guillemet: '«/opt/my tools/single-guillemet.sh'
Prefix backtick equals: `=/opt/my tools/backtick-equals.sh`
Prefix backtick colon: `:/opt/my tools/backtick-colon.sh`
Prefix backtick plus: `+/opt/my tools/backtick-plus.sh`
Prefix backtick at: `@/opt/my tools/backtick-at.sh`
Prefix backtick paren: `(/opt/my tools/backtick-paren.sh`
Prefix backtick bracket: `[/opt/my tools/backtick-bracket.sh`
Prefix backtick brace: `{/opt/my tools/backtick-brace.sh`
Prefix backtick comma: `,/opt/my tools/backtick-comma.sh`
Prefix backtick semi: `;/opt/my tools/backtick-semi.sh`
Prefix backtick pipe: `|/opt/my tools/backtick-pipe.sh`
Prefix backtick and: `&/opt/my tools/backtick-and.sh`
Prefix backtick bang: `!/opt/my tools/backtick-bang.sh`
Prefix backtick hash: `#/opt/my tools/backtick-hash.sh`
Prefix backtick percent: `%/opt/my tools/backtick-percent.sh`
Prefix backtick caret: `^/opt/my tools/backtick-caret.sh`
Prefix backtick gt: `>/opt/my tools/backtick-gt.sh`
Prefix backtick guillemet: `«/opt/my tools/backtick-guillemet.sh`
Blocked letter: "x/opt/tools/letter.sh"
Blocked digit: '1/opt/tools/digit.sh'
Blocked dot: `x./opt/tools/dot.sh`
Blocked slash: "x//opt/tools/slash.sh"
Blocked dollar: 'x$/opt/tools/dollar.sh'
Blocked hyphen: `x-/opt/tools/hyphen.sh`
Blocked variable: "$X/opt/tools/unknown.sh"

Use `ls` in /opt/my dir/a.sh or `pwd`
See "foo" /opt/my dir/a.sh "bar"
See 'foo' /opt/my dir/a.sh don't
``/opt/my `dir`/a.sh``
"a='/opt/a' b='/opt/b.sh'"
"PATH=/usr/bin:/opt/tools/colon-path.sh"
"./a.md:/opt/tools/after-colon-nonscript.sh"
".agents/scripts/fixture-no-ext; echo hi"
"(.agents/scripts/fixture-no-ext)"
"https://example.com/a.md /opt/my tools/after-url.sh"
"a//b=/opt/my tools/after-dslash.sh"
See "**Run** /opt/my tools/em-in-quote.sh" and "*/opt/my tools/em-wrap.sh*"

```sh
echo `` `/opt/my dir/unclosed-dt.sh`
echo `` `ls` /opt/my dir/not-paired.sh
```

<div><img src="/static/a.js"></div>

<div>
  see <img src="/static/b.js">
</div>

<div>
  <a href="/static/a.js">1</a> <a href="/static/b.js">2</a>
</div>

<script src="/static/a.js"></script><script src="/static/b.js"></script>

<div>
  It's <img src="/static/apos.js">
</div>

<div>
  <img alt="a
  <b>" src="/static/attr-tag.js">
</div>

> <img
> src="/static/bq-a.js">

> > <img
> > src="/static/nbq-a.js">

> <script
> src="/static/bq-script.js">
> </script>

<img title="src='/opt/tools/in-title-attr.sh'">
<div data-info="href=/opt/tools/in-data-attr.sh">
<my-component>/opt/tools/custom-cont.sh
</my-component>
<code_dir>/opt/tools/ph-underscore.sh
<fő_mappa>/opt/tools/ph-unicode.sh

> <my-component>/opt/tools/bq-blank.sh
>
> </my-component>

> <my-component>/opt/tools/bq-cont.sh
> </my-component>

Word-final apostrophe: users' '/opt/my tools/after-word-apostrophe.sh'
Word-medial in single quote: '/opt/a's/medial-sq.sh'
Word-final closes open quote: see 'users' /opt/tools/after-closed-users.sh
Inner word-final in double quotes: "the users' '/opt/my tools/inner-apos.sh' trailing"
Inner medial in backticks: `don't '/opt/my tools/bq-apos.sh' trailing`
Non-raw closing tag code span: <x>/opt/tools/ph-code.sh `</x>`
Non-raw closing tag comment: <x>/opt/tools/ph-comment.sh <!-- </x> -->
Non-raw closing tag attr: <x>/opt/tools/ph-attr.sh <y title="</x>">
Non-raw closing tag escape: <x>/opt/tools/ph-esc.sh \</x>
<x>/opt/tools/ph-next-code.sh
`</x>`
<pre>
<img src="/static/pre-img.js">
</pre>
<pre><img src="/static/pre-inline.js"></pre>
<pre>
/opt/tools/pre-plain.sh
</pre>
Obsolete HTML: <center>/opt/tools/obs-center.sh and <font>/opt/tools/obs-font.sh and <tt>/opt/tools/obs-tt.sh
```python /opt/tools/py-info.sh
print(1)
```
~~~js /opt/tools/js-info.sh
console.log(1)
~~~
> ```python "/opt/my tools/bq-info.sh"
> print(1)
> ```
Spaced brace home and mid-up: `${HOME}/my tools/brace-home-space.sh`, "a/../../my tools/mid-up-dq.sh", `a/b/../../../my tools/mid-up-bq.sh`
URL query and fragment: https://example.com/x?a=1&f=/opt/tools/url-q.sh and "https://example.com/x?f=/opt/tools/url-dq.sh"
URL fragment code: `https://example.com/x#/opt/tools/url-bq.sh`
Extensionless scripts: .agents/scripts/fixture-no-ext and `.agents/skills/other/scripts/tool`
Tab destination: [t](/opt/tools/tab-dest.sh	)
[extra](references/extra.md)
