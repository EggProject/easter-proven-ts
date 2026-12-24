# Elements of the language and their probes

[Coverage of TypeScript](coverage.md) lists constructs by topic. This document goes the other way: it takes every element of the sources below and names the probe that shows it, or the reason why it has none. The status of a probe stands in its row in the lists.

```mermaid
flowchart LR
  A["Element of a source"] --> B{"Can a program that compiles contain it?"}
  B -->|yes| C["Probe"]
  C --> D["Row with a status in docs/coverage"]
  B -->|"no, or it is the same as another element"| E["Reason in the table of the elements without a probe"]
```

| Source                                                                         | Elements                                                                            | What keeps the table complete                                                                   |
| ------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `SyntaxKind` of the installed TypeScript                                       | [syntax kinds](coverage-elements/syntax-kinds.md)                                   | `tests/elements.test.mjs` compares the names with the installed compiler and parses every probe |
| The global object of the installed Node.js                                     | [built-in functions and values](coverage-elements/built-in-functions-and-values.md) | the same test compares the names with a fresh global object                                     |
| [ECMAScript 2027](https://tc39.es/ecma262/multipage/)                          | [clauses](coverage-elements/clauses-of-ecmascript.md)                               | read by hand on 2026-12-24                                                                      |
| [TypeScript handbook](https://www.typescriptlang.org/docs/handbook/intro.html) | [sections](coverage-elements/sections-of-the-typescript-handbook.md)                | read by hand on 2026-12-24                                                                      |
