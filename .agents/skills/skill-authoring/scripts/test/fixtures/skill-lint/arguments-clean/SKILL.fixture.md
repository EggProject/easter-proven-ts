---
name: arguments-clean
description: Takes arguments the safe way.
---
# Clean arguments

Command form: `/arguments-clean <issue-number>`. Work on issue $ARGUMENTS. If it is empty, take the number from the message or ask.

- Status: !`git status --short`
- Literal: !`echo \$ARGUMENTS \$1`
- Not a shell line: KEY=!`echo $ARGUMENTS`

A literal price is \$1.00.

```!
node --version
```
