/**
 * Internal helper of @ts-contracts/types. It is not exported from the package
 * entry point, and @ts-contracts/plugin rejects (CP020) any use of it outside
 * this package, so application code cannot define new contracts.
 *
 * `Base` is the runtime type, `Condition` is the predicate source. The brand
 * makes each contract a distinct type that survives inference, generics and
 * arrays. The predicate is parsed by the plugin with a whitelisted grammar;
 * it is never copied into emitted JavaScript.
 */
declare const contractBrand: unique symbol;

export type Contract<Base extends number | string, Condition extends string> = Base & {
  readonly [contractBrand]: Condition;
};
