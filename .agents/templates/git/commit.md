# Commit message template

<!--
Header:  <type>(<scope>): <subject> (<ISSUE-KEY>)
  - type: feat | fix | docs | style | refactor | perf | test | build | ci | chore | revert
  - scope: optional, the module or area touched (e.g. auth, api, ui)
  - subject: imperative mood, lowercase start, no trailing period, header max 72 chars
  - the issue key is mandatory when the work has an issue
  - without an issue (e.g. the session-end commit of the session's own `.claude` changes) the header carries no key: drop the `({{issue_key}})` part and the `Refs:` footer
Body:    What / Why / How, wrapped at 72 chars, separated from the header by a blank line
Footer:  optional; `BREAKING CHANGE: <description>` (or `!` after type/scope), `Refs: <ISSUE-KEY>`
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
Refs: {{issue_key}}
```
