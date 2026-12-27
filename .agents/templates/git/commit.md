# Commit message template

<!--
Header:  <type>(<scope>): <subject> (<ISSUE-KEY>)
  - type: feat | fix | docs | style | refactor | perf | test | build | ci | chore | revert
  - scope: optional, the module or area touched (e.g. auth, api, ui)
  - subject: imperative mood, lowercase start, no trailing period, header max 72 chars
  - the issue key is mandatory when the work has an issue
  - without an issue (e.g. the session-end commit of the session's own `.claude` changes) the header carries no key: drop the `({{issue_key}})` part and the `Refs:` footer
Body:    What / Why / How, wrapped at 72 chars, separated from the header by a blank line
Footer:  optional; `BREAKING CHANGE: <description>` (or `!` after type/scope), `Research: <source>`, `Common cause: <cause>`, `Refs: <ISSUE-KEY>`
  - `Research:` is mandatory when the commit changes the code of the plugin (`packages/`), and the hook refuses the commit without it: a link outside of this repository to what the web search found, one line for each source, or `Research: searched "<the words>", nothing found`; it stays on one line, also beyond 72 chars. In every other commit without a search, delete the line. After the second failed repair of a defect, the next commit names what the new search found
  - `Common cause:` is mandatory when something is repaired after a review in parts, after its closing run, or after the third run of a review or a later one, in a commit before the next run: after a review in parts the cause that the commit repairs, otherwise the cause that the findings of all runs share, or `Common cause: none, <why the findings have nothing in common>`; it stays on one line. Otherwise delete the line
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
Common cause: {{cause_that_the_findings_of_all_runs_share}}
Refs: {{issue_key}}
```
