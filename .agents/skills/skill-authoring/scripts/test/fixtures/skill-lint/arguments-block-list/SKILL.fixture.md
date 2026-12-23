---
name: arguments-block-list
description: Declares argument names as a block list.
arguments:
  - issue
  - branch
---
# Arguments block list

- Issue: !`gh issue view $issue`
- Branch: !`git checkout $branch`
