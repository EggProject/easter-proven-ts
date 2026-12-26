**Reader of this wiki: an AI agent that writes or repairs TypeScript code checked by `@easter-proven-ts/plugin`, or that works on the code of the plugin.** How the code of the plugin works, and why, stands in the four pages whose names begin with Inside. Every page answers one question on its own and links to the code or the test it was written from. The pages describe the `main` branch.

The plugin runs inside [ttsc](https://github.com/samchon/ttsc), a compiler for TypeScript 7. At build time it asks the solver z3 whether any input can make a value break the condition of its declared type, for example `PositiveOrZeroNumber`. If one can, the build fails and shows the values. The emitted JavaScript checks the parameters and the return values again when it runs.

## Where to start

```mermaid
flowchart TD
  A{"What do you have?"}
  A -->|"a build that printed [CPnnn]"| B["Reading an error: go to the heading of the code"]
  A -->|"code to write"| C["Types and conditions, then One owner at a time"]
  A -->|"input from a user, a file or a service"| D["Data from outside"]
  A -->|"a green build and a wrong value"| E["What is proven: where the known holes are listed"]
  A -->|"the code of the plugin or a setting of the repository to change"| J["Inside the plugin, then the page of the part"]
  B --> F["Change the code and run npx ttsc check"]
  F --> G{"Exit code 0?"}
  G -->|yes| H["Done"]
  G -->|"no, a new idea for the repair"| F
  G -->|"no, no idea left"| I["Leave the build red and report"]
```

## Rules for every repair

1. Repair the value or the type that is wrong. The moves that only silence an error are listed in [Safeguards](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards).
2. Run `npx ttsc check` after every change. Only exit code 0 is a success.
3. When you find no repair, leave the build red and report the `CP` code, the `file:line`, what you tried and the open question. [Contributing](https://github.com/EggProject/easter-proven-ts/wiki/Contributing) says what a report about the plugin itself needs.

## Pages

| Page                                                                                                         | Open it when                                                                                                                                                                                                         |
| ------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [Getting started](https://github.com/EggProject/easter-proven-ts/wiki/Getting-Started)                       | the plugin has to be added to a project, or you doubt that it runs                                                                                                                                                   |
| [Types and conditions](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions)             | you choose the type of a parameter, a field or a return value                                                                                                                                                        |
| [Reading an error](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error)                     | the build printed a `CP` code                                                                                                                                                                                        |
| [Data from outside](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside)                   | a value comes from a form, a request, JSON or another package, the project imports JavaScript through a declaration file, or TypeScript reports an error in a generated declaration file                             |
| [Work without an end](https://github.com/EggProject/easter-proven-ts/wiki/Work-Without-an-End)               | a loop goes on without an end on purpose, such as the main loop of a server, or it waits for something from outside                                                                                                  |
| [Use it in your project](https://github.com/EggProject/easter-proven-ts/wiki/Use-It-in-Your-Project)         | the project is built with Node.js, Vite, React or Next.js                                                                                                                                                            |
| [What is proven](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven)                         | you need to know what a green build does not show                                                                                                                                                                    |
| [How the proof works](https://github.com/EggProject/easter-proven-ts/wiki/How-the-Proof-Works)               | you need to know which facts the prover keeps and which it drops                                                                                                                                                     |
| [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time)               | the code changes, stores, returns or captures an object or an array                                                                                                                                                  |
| [Safeguards](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards)                                 | you are about to change a type, a cast, the configuration or a build script to get a green build                                                                                                                     |
| [Speed](https://github.com/EggProject/easter-proven-ts/wiki/Speed)                                           | a check takes long                                                                                                                                                                                                   |
| [Contributing](https://github.com/EggProject/easter-proven-ts/wiki/Contributing)                             | the plugin itself is wrong                                                                                                                                                                                           |
| [Inside the plugin](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Plugin)                   | you change the code of the plugin, add or change a setting of the repository, look for the part that does something, the check for the path of a home folder stopped a commit or is red, or the check `audit` is red |
| [Inside the solver](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Solver)                   | you change how z3 is found, run or asked, or its version                                                                                                                                                             |
| [Inside the prover](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover)                   | you change what is proven: types, statements, objects, arrays, loops, promises                                                                                                                                       |
| [Inside the ownership rules](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Ownership-Rules) | you change a rule behind `CP401`, `CP402`, `CP403` or `CP404`, or what is known after a call                                                                                                                         |

Source of the exit codes and of the order of the steps: [main.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/main.go).
