/**
 * Internal helper of @easter-proven-ts/types. It is not exported from the package
 * entry point, and @easter-proven-ts/plugin rejects (CP020) any use of it outside
 * this package, so application code cannot define new contracts.
 *
 * A contract is a plain alias of its base type: TypeScript sees `number` or
 * `string`, and the condition is tracked by the plugin, not by the type
 * system. `Condition` is the predicate source; the plugin parses it with a
 * whitelisted grammar and never copies it into emitted JavaScript.
 */
export type Contract<Base extends number | string, Condition extends string> = Base;
