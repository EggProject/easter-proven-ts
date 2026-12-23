# Security

Report a security problem in [an issue](https://github.com/EggProject/easter-proven-ts/issues/new/choose), like every other bug, or in private: [Report a vulnerability](https://github.com/EggProject/easter-proven-ts/security/advisories/new).

A report needs the same proof as a bug: the smallest program or steps that show the problem, the complete output, and why each step follows from the one before it. The [AI policy](AI_POLICY.md) applies.

## What is a security problem

- The source code that the plugin checks makes it run a foreign program or foreign code, or read or change files it should not.
- The emitted JavaScript does something that neither the source code nor its runtime checks ask for.
- The plugin runs another solver than the pinned one.
- Somebody without write access can change this repository or its releases, or read a secret of its workflows.

Wrong code that the plugin accepts is a bug, not a security problem: [open an issue](https://github.com/EggProject/easter-proven-ts/issues/new/choose).

## Versions

Only the newest version is supported. A fix goes into `main` and the next version.
