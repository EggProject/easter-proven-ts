# Commit message template

<!--
Header:  <type>(<scope>): <subject> (<ISSUE-KEY>)
  - type: feat | fix | docs | style | refactor | perf | test | build | ci | chore | revert
  - scope: optional, the module or area touched (e.g. auth, api, ui)
  - subject: imperative mood, lowercase start, no trailing period, header max 72 chars
  - the issue key is mandatory when the work has an issue
  - without an issue (e.g. the session-end commit of the session's own `.claude` changes) the header carries no key: drop the `({{issue_key}})` part and the `Refs:` footer
Body:    What / Why / How, wrapped at 72 chars, separated from the header by a blank line
Footer:  optional; `BREAKING CHANGE: <description>` (or `!` after type/scope), `Research: <source>`, `Refs: <ISSUE-KEY>`
  - `Research:` is mandatory when the commit changes the code of the plugin (`packages/`), and the hook refuses the commit without it: a link outside of this repository to what the web search found, one line for each source, or `Research: searched "<the words>", nothing found`; it stays on one line, also beyond 72 chars. In every other commit without a search, delete the line. After the second failed repair of a defect, the next commit names what the new search found
  - fill every {{placeholder}}; repeat a list line as many times as needed
  - drop the `({{scope}})` part when there is no scope
  - keep the `BREAKING CHANGE:` line only for a breaking change, otherwise delete it
-->

```text
{{type}}({{scope}}): {{subject}} ({{issue_key}})

What:
- {{what}}

Why:
- {{why}}

How:
- {{how}}

BREAKING CHANGE: {{description}}
Research: {{link_or_search_without_a_result}}
Refs: {{issue_key}}
```
