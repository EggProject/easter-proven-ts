<!--
Title:   <type>(<scope>): <subject> (<ISSUE-KEY>)
  - type, scope and subject follow the commit header rules in commit.md
  - the issue key is mandatory in the title when the work has an issue; a pull request for several small issues carries all their keys, or none when they do not fit
Body:    What / Why / How; every list goes inside a collapsible <details> block
  - fill every {{placeholder}}; repeat a list line as many times as needed
  - Reviews: always filled before the merge. One line for the run of `code-review --fix` with the full hash of the commit that it read, one for `security-review` when it ran, and one for each finding that was not repaired, with its reason or its issue; no finding stays open. When every finding was repaired, `- Not repaired: none`
  - Testing is always filled, with what ran before the push. A change of the plugin adds the numbers of the wrong programs on the base branch and on the change; a change that replaces working code adds, for each thing the old code does, the test that shows it on the new code. Remove the Screenshots section when there is no UI change
  - Sources: the words that were searched, and each claim with its primary link and two confirmations; what they do not confirm is called unverified; when the search found nothing, `- Found: nothing`. The check `title` demands the section when the pull request changes the code of the plugin (`packages/`)
  - Defects moved to an issue: always filled, the check `title` demands it. One line for each issue that took a defect found in this work, with what exactly prevents the repair in this pull request; "out of scope", "later" or "was there before" is no reason. The issue says the same under its heading "Miért külön issue". When there is none, `- None`
-->

## What
{{what_summary}}

<details>
<summary>Changes</summary>

- {{change}}

</details>

## Why
{{why_summary}}

<details>
<summary>Reasons</summary>

- {{reason}}
- Issue: {{issue_key}}

</details>

## How
<details>
<summary>Implementation</summary>

- {{implementation_detail}}

</details>

## Sources
<details>
<summary>Web research</summary>

- Searched: {{searched_words}}
- Found: {{claim}}: {{primary_link}}, {{confirmation}}, {{second_confirmation}}

</details>

## Defects moved to an issue
<details>
<summary>Why they are not repaired here</summary>

- #{{issue_number}}: {{what_prevents_the_repair_here}}

</details>

## Reviews
<details>
<summary>Runs and findings</summary>

- {{review}} read {{commit_hash}}
- Not repaired: {{finding}}: {{reason_or_issue}}

</details>

## Testing
<details>
<summary>Steps</summary>

1. {{test_step}}

</details>

## Screenshots / Videos
<details>
<summary>{{screenshot_caption}}</summary>

{{screenshot_or_video_link}}

</details>
