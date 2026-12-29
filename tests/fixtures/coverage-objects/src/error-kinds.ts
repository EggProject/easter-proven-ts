import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function counted(): PositiveOrZeroNumber {
  return new AggregateError([new EvalError("a"), new ReferenceError("b"), new SyntaxError("c"), new TypeError("d"), new URIError("e")]).errors.length;
}
export function countedWrong(): PositiveOrZeroNumber {
  return new AggregateError([new EvalError("a")]).errors.length - 2;
}
