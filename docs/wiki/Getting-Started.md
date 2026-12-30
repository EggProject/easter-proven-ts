How to add the plugin to a project, run it, and see that it runs.

## Install

The packages are not on npm. A project uses them from a clone of the repository, with `file:` dependencies; [Install in the README](https://github.com/EggProject/easter-proven-ts/blob/main/README.md#install) has the `package.json` entries, the versions and the supported platforms. A working project to copy from is [examples/node-cli](https://github.com/EggProject/easter-proven-ts/tree/main/examples/node-cli).

## Configure

ttsc starts the plugin by itself when the nearest `package.json` lists it in `dependencies` or `devDependencies`. Write the entry in `compilerOptions.plugins` of `tsconfig.json` all the same: it holds the option `exclude`, and with it ttsc stops with an error when the plugin is not installed:

```json
{
  "compilerOptions": {
    "strict": true,
    "plugins": [{ "transform": "@easter-proven-ts/plugin" }]
  }
}
```

`strict` has to be on, with all of its options: the proofs rely on them, and a project without them gets [CP900](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp900), or `TS5108` of TypeScript for `"alwaysStrict": false`. The only option of the plugin is `exclude`, a list of package names. [Safeguards](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude) says what it does, and which two errors it may answer.

## Run

```sh
npx ttsc check            # TypeScript and the proofs, writes nothing
npx ttsc build --emit     # also writes JavaScript with the runtime checks
```

| Exit code | Meaning                                                                   |
| --------- | ------------------------------------------------------------------------- |
| 0         | no TypeScript error and no `CP` error; the warning `CP201` can be printed |
| 2         | at least one error; after a `CP` error no JavaScript is written           |

ttsc checks one project at a time. The `tsconfig.json` of [the Vite template for React](https://github.com/vitejs/vite/blob/main/packages/create-vite/template-react-ts/tsconfig.json) names no source, only two projects under `references`, so checking it is [CP900](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp900). Write the entry into both of these projects and check each one:

```sh
npx ttsc check -p tsconfig.app.json
npx ttsc check -p tsconfig.node.json
```

The first run compiles the plugin from its Go source, so it takes longer than the next ones. Let it finish.

`npx tsc` is no replacement: it does not load the plugin. The wrong function below passes `npx tsc --noEmit` with exit code 0.

## See that the plugin runs

A green build does not show that the plugin ran. Add this wrong function to a file of the project and run `npx ttsc check`:

```ts
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function applyDiscount(
  total: PositiveOrZeroNumber,
  discount: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return total - discount;
}
```

The check must fail with this message:

```text
[CP100] Contract violated: return value of applyDiscount can break PositiveOrZeroNumber (Number.isFinite(value) && value >= 0).
  at:              src/discount.ts:7
  hypotheses:      total: PositiveOrZeroNumber (Number.isFinite(value) && value >= 0); discount: PositiveOrZeroNumber (Number.isFinite(value) && value >= 0)
  counterexample:  total = 0, discount = 22647.95542553156 => returns -22647.95542553156
```

Then repair the return value, and the check passes:

```ts
export function applyDiscount(
  total: PositiveOrZeroNumber,
  discount: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return discount >= total ? 0 : total - discount;
}
```

If the wrong function passes, look for one of these causes first: neither an active entry in `tsconfig.json` nor `package.json` names the plugin, `ttsc` ran with `--no-plugins`, another plugin of ttsc took its place, the file is not in the `include` of that `tsconfig.json`, or another command than `ttsc` ran. [When the plugin runs](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#when-the-plugin-runs) names the known cases in which ttsc does not run the plugin.

Sources: [the wrong function](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/steel-thread-buggy/src/discount.ts) with [its message](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/steel-thread-buggy/expect.json), [the repaired one](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/steel-thread-fixed/src/discount.ts), [only `references`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-only-references/expect.json), [the exit codes](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/main.go).
