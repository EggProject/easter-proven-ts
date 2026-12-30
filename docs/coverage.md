# Coverage of TypeScript

The main goal (AGENTS.md, Rules) is to prove every construct of TypeScript at build time. The lists below hold every construct of the language and of its built-in library with its status, the probe that shows it and the planned approach, or the evidence that no known method proves it. They are maintained with the code: every change that alters what the plugin proves updates them in the same commit, and `tests/coverage.test.mjs` (part of `npm test`) fails when a linked probe is missing, when a probe is not linked, when the last cell of a row is empty or cut off in the middle of a sentence, when the result a probe records is not the status of its row, or when the row of a known defect links no issue.

[Elements of the language and their probes](coverage-elements.md) shows that nothing was left out: it goes through the syntax kinds of the parser, the built-in functions and values, the clauses of ECMAScript and the sections of the TypeScript handbook, and names a probe or a reason for each. `tests/elements.test.mjs` fails when a new version of TypeScript or of Node.js brings an element that is missing there.

```mermaid
flowchart TD
  A["The probe of a construct"] --> B{"ttsc check"}
  B -->|"the wrong program is CP100 or CP401 to CP403, the correct one passes"| C["PROVEN"]
  B -->|"CP200"| D{"Does the value come from outside the program, or does another text or field run than the plugin reads?"}
  D -->|yes| E["CP200-BY-DESIGN"]
  D -->|no| F["CP200"]
  B -->|"the wrong program passes"| G{"Does the emitted check stop it?"}
  G -->|yes| H["RUNTIME-ONLY"]
  G -->|no| I["SILENT"]
  B -->|"a crash, or CP100 for a correct program"| J["BUG"]
  B -->|"the correct program passes"| K{"Does an emitted check stop it?"}
  K -->|yes| J
  K -->|no| L["The result of the wrong program decides"]
```

## Lists

| Topic                                                          | Constructs                                                                 |
| -------------------------------------------------------------- | -------------------------------------------------------------------------- |
| [Types](coverage/types.md)                                     | assertions, narrowing, generic, conditional, mapped, tuple and enum types  |
| [Ownership](coverage/ownership.md)                             | who may change or keep a value: parameters, copies and resources           |
| [Writes](coverage/writes.md)                                   | assignments and other changes, and reading a value again after them        |
| [Calls](coverage/calls.md)                                     | parameters, callbacks, overloads, recursion and code of other packages     |
| [Numbers and strings](coverage/numbers-and-strings.md)         | operators, `Math`, conversions, text and dates                             |
| [Loops and control flow](coverage/control-flow.md)             | loops, branches, exceptions and termination                                |
| [Objects](coverage/objects.md)                                 | built-in functions on objects, arrays, maps and sets, and property access  |
| [Classes and asynchronous code](coverage/classes-and-async.md) | class members, promises, generators and shared memory                      |
| [Modules](coverage/modules.md)                                 | imports, exports, namespaces, declarations and code outside every function |
| [JSX and packages](coverage/jsx-and-packages.md)               | JSX elements, React and Effect                                             |

## Statuses

- PROVEN: a wrong program is CP100 or an error about its owners (CP401, CP402, CP403), or fails with the type error that a comment hides, and the correct one passes. The probe has a function of each kind.
- CP200: the build fails with CP200 on a correct program, or gives CP200 instead of CP100 for a wrong one; the construct is not proven yet. The checker of typescript-go already provides narrowing, conditional type resolution, overload resolution and the control-flow graph, which most planned approaches use.
- CP200-BY-DESIGN: the value comes from outside the analysed program and needs a guard (`if (!(Number.isFinite(value) && value >= 0)) throw ...`). The build fails with CP200 until the guard is there. Five rows are without a value from outside, and no guard helps there: for "Text that is not valid UTF-8" the bytes have to be [repaired](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#the-reason-is-the-byte--is-not-valid-utf-8), and for "Field name in two spellings, one of them with split surrogates" and the three rows of "Writes" about a field name with split surrogates in a type argument or a constant key the name has to be written in one way.
- RUNTIME-ONLY: the build passes and the emitted runtime check stops the wrong value of the probe where it is returned or passed as a type with a condition. The same wrong value that does not reach such a place passes, also at run time.
- SILENT: a wrong program passes the build and runs without a contract violation.
- BUG: the plugin crashes, a correct program is disproved, or the emitted code of a correct program throws.
- NOT PROBED: no probe yet.

A status holds for the forms its probe shows, because no list of programs is complete. Another form of the same construct can have another result, and a row can point to the row of such a hole. The rows with the status SILENT or BUG are the list of the known holes that a probe shows. A new one goes into the row of its cause, with a function in its probe, or into a row of its own when no row has that cause.

A known defect belongs to an issue. A row with the status SILENT or BUG therefore links its issue in the last cell, and so does a row with the status RUNTIME-ONLY, unless it says that the result is so by nature, because no build can see the caller or the code. The proof and the plan of the repair stand in the issue. Rows with the same cause link the same issue. The wiki has no list of the defects.

A row that stays CP200 after the web search and an attempt of our own starts with `Evidence:`. It links the primary source and two confirmations independent of it, or says what was searched and calls the claim `unverified`, and after `Tried:` it says what the attempt was and where it failed.

## Probes

Each probe is a file of a fixture under `tests/fixtures`. The name of the fixture ends with the topic: `coverage-<topic>` for PROVEN, CP200 and CP200-BY-DESIGN, `coverage-runtime-only-<topic>` for RUNTIME-ONLY, `known-hole-silent-<topic>` for SILENT, and `known-hole-false-disproof-<topic>` (CP100 for a correct program, or CP200 where the row says so) and `known-hole-false-violation-<topic>` (a correct program that throws at run time) for BUG. A program that stops the plugin with a `panic` gets a `known-hole-*` fixture of its own; there is none today. A topic can have more than one fixture where a construct needs other compiler options or changes the result of the code beside it. The expect.json of a `known-hole-*` fixture asserts today's wrong behaviour, so it fails once the hole is fixed ([Inside the plugin](wiki/Inside-the-Plugin.md#where-a-behaviour-is-tested)). The status was set from the actual result at this commit (z3 5.5.0); the survey at commit 5e86557 (z3 4.13.4) is the source of the first rows, and those whose result changed since then say so.
