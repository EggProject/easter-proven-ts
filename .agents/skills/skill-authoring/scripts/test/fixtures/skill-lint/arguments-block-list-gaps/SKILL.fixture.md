---
name: arguments-block-list-gaps
description: Declares argument names in a block list with a blank line and a comment.
arguments:
  - issue

  # the branch to check out
  - branch # trailing comment
---
# Block list with gaps

!`git checkout $branch`
