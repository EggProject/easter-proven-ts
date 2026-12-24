What does not repair an error, what hides one, and how a project notices the second kind.

## Moves that change nothing

| Move                                                                                                                                                  | Result                                                                                                                                                                                                                    |
| ----------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [`value as PositiveOrZeroNumber`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/cast.ts)                    | `CP100` stays                                                                                                                                                                                                             |
| [`value!`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/non-null-assertion.ts)                          | `CP100` stays                                                                                                                                                                                                             |
| [`satisfies`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/satisfies-operator.ts)                       | `CP100` stays                                                                                                                                                                                                             |
| [`// @ts-ignore` above the line](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/suppressed-line.ts)          | `CP100` stays                                                                                                                                                                                                             |
| [`// @ts-nocheck` at the top of the file](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/suppressed-file.ts) | `CP100` stays                                                                                                                                                                                                             |
| [a condition type of your own](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/own-condition.ts)              | `CP020`                                                                                                                                                                                                                   |
| [the options `rlimit` or `z3Path`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/config-removed-options/expect.json)        | `CP900`                                                                                                                                                                                                                   |
| [another z3 on `PATH` or in the package](https://github.com/EggProject/easter-proven-ts/blob/main/tests/solver.test.mjs)                              | never run; a changed file in the package is `CP900`                                                                                                                                                                       |
| [another variable name](https://github.com/EggProject/easter-proven-ts/blob/main/tests/renaming.test.mjs)                                             | the same message, except when the name is the other spelling of [a field name in two spellings](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#the-reason-is-the-program-also-writes-this-name-as-) |

## Moves that hide an error

These make the build green and leave the defect in the program. Do not use them to repair an error. When one of them seems necessary, leave the build red and say so in your report.

| Move                                                                                                                                            | What it does                                                                                                                                                                                                                                                               |
| ----------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| a condition type such as `PositiveOrZeroNumber` replaced by `number`                                                                            | the function is no longer proven, and its callers lose the fact. The one exception is [a helper whose result can leave an integer type](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#calculate-with-an-integer), whose callers test the result |
| a package added to `exclude`                                                                                                                    | its functions are no longer looked at, see [below](#exclude)                                                                                                                                                                                                               |
| [`"enabled": false`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/config-disabled/tsconfig.json) in the plugin entry | the plugin does not run; the wrong function passes                                                                                                                                                                                                                         |
| `ttsc check` removed from a script or replaced by `tsc`                                                                                         | nothing is proven                                                                                                                                                                                                                                                          |
| a file taken out of `include`                                                                                                                   | the file is not checked, unless [a checked file imports it](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/config-include/expect.json)                                                                                                            |
| code moved into [a form that is not checked](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass)       | the wrong value passes                                                                                                                                                                                                                                                     |
| a `catch` that swallows a `ContractViolation`                                                                                                   | the check at run time finds the defect, and nobody sees it                                                                                                                                                                                                                 |

A changed type in a signature is a changed requirement. Name it in your report, also when it is right.

## exclude

```json
{ "transform": "@easter-proven-ts/plugin", "exclude": ["some-lib", "@some-scope"] }
```

`exclude` lists packages whose functions the plugin does not analyse; `"@some-scope"` covers every package of the scope. A call into one gives an unknown value of its declared type, and an object passed to it is given away, because its code can store it: a use after the call is `CP401` ([test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/exclude-on/src/main.ts)). It exists for the case that the plugin is wrong about a package. It also hides two errors in the declaration files and in the files under `node_modules` of the package: [a byte that is not valid UTF-8](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#the-reason-is-the-byte--is-not-valid-utf-8) and [a field name in two spellings](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#the-reason-is-the-program-also-writes-this-name-as-). The TypeScript source of a workspace package outside `node_modules` is a file of the project: `exclude` hides neither error there.

It does not make a result proven. The value still needs a guard:

```ts
export function guarded(value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const scaled = scale(value);
  return scaled >= 0 && scaled < Infinity ? scaled : 0;
}
```

## Guard the configuration in the CI

The project that uses the plugin has to notice a changed plugin entry itself. This CI step compares the entry with a reviewed copy in `ci/plugin-entry.json` and fails when they differ. It needs a `tsconfig.json` without comments. The copy holds the entry on one line, as the step prints it when it fails; a formatted copy never matches:

```sh
node -e 'const fs = require("node:fs"); const entry = JSON.stringify(JSON.parse(fs.readFileSync("tsconfig.json", "utf8")).compilerOptions.plugins); if (entry !== fs.readFileSync("ci/plugin-entry.json", "utf8").trim()) { console.error("the @easter-proven-ts/plugin entry changed: " + entry); process.exit(1); }'
```

It finds a new package in `exclude` and `"enabled": false`. It does not find a changed `include` or a changed build script.

Sources: the linked tests, [the options](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/configuration/configuration.go), [the excluded package](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/exclude-on/src/main.ts).
