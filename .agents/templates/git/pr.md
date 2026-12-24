<!--
Title:   <type>(<scope>): <subject> (<ISSUE-KEY>)
  - type, scope and subject follow the commit header rules in commit.md
  - the issue key is mandatory in the title when the work has an issue; a pull request for several small issues carries all their keys, or none when they do not fit
Body:    What / Why / How; every list goes inside a collapsible <details> block
  - fill every {{placeholder}}; repeat a list line as many times as needed
  - Testing is always filled; remove the Screenshots section when there is no UI change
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
