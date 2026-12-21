# Coverage of TypeScript

The main goal (AGENTS.md, Rules) is to prove every construct of TypeScript at build time. This table lists every construct with its status. A construct stays unproven only with evidence that no known method proves it, or that proving it is very hard for us too; that evidence goes in the last column.

- Construct: the language construct, as the TypeScript handbook or the ECMAScript specification names it.
- Status: proven, partly proven, or not proven yet.
- Probe: the fixture or the unit test that shows the status.
- Planned approach or evidence: the library or the published method that proves it, or the sources that show that no known method does.

| Construct | Status | Probe | Planned approach or evidence |
| --------- | ------ | ----- | ---------------------------- |
