---
name: argument-shell-line
description: Runs commands with arguments.
arguments: issue branch
---
# Argument in a shell line

Work on $ARGUMENTS.

- Diff: !`gh pr diff $ARGUMENTS`
!`git log $ARGUMENTS[1]`
- Issue: !`gh issue view $issue`
- Count: !`echo \\$0`
- Escaped: !`echo \$ARGUMENTS`
- Not a shell line: KEY=!`echo $branch`

```!
git checkout $branch
git status
```

After the block: $branch.
