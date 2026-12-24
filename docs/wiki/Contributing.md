What to do when the plugin itself is wrong, and where the rules for changing it stand.

## Is it the plugin?

| You see                                                                     | It is                                                                                                                                                                                                                                                                                                                                                 |
| --------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `CP100` with values that no caller can pass, because the types exclude them | a defect of the plugin                                                                                                                                                                                                                                                                                                                                |
| `CP100` with `Infinity`, `NaN` or rounding                                  | the code, when the value comes from arithmetic, see [CP100](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp100); except in [the forms in which the plugin is wrong](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#correct-programs-that-fail), such as the length of a `string` or a calculation with it |
| `CP200` on correct code                                                     | a limit of the plugin, no defect; use [a form that passes](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp200)                                                                                                                                                                                                                |
| a wrong value and a green build                                             | a hole; look first at [the known ones](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass)                                                                                                                                                                                                                   |
| `panic` in the output                                                       | a defect of the plugin                                                                                                                                                                                                                                                                                                                                |

## Report it

1. Look for the construct in [the issues](https://github.com/EggProject/easter-proven-ts/issues) and in the lists that [docs/coverage.md](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage.md) leads to.
2. Reduce the code to the smallest function that still shows it.
3. Collect the function, the whole message, the commit of the plugin and the operating system.
4. Show step by step why the answer is wrong: for a false `CP100`, which type excludes the values; for a hole, the call and the wrong value it returns.
5. Open an issue with [its form](https://github.com/EggProject/easter-proven-ts/issues/new/choose). An issue without such a proof is not accepted ([CONTRIBUTING.md](https://github.com/EggProject/easter-proven-ts/blob/main/CONTRIBUTING.md)).

Do not weaken the types of the project while the defect is open. If no other form passes, leave the build red and hand the decision to a human.

## Change the plugin

The commands are in [Development in the README](https://github.com/EggProject/easter-proven-ts/blob/main/README.md#development). [Inside the plugin](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Plugin) says which part of the code does what and leads to the pages about the solver, the prover and the ownership rules. The rules for the work are in [AGENTS.md](https://github.com/EggProject/easter-proven-ts/blob/main/AGENTS.md) and in the skills of [.agents/skills](https://github.com/EggProject/easter-proven-ts/tree/main/.agents/skills): each fixed defect gets a test that fails without the fix, and each change of what is proven updates the row of the construct in [docs/coverage](https://github.com/EggProject/easter-proven-ts/tree/main/docs/coverage) and the pages of this wiki in the same pull request.
