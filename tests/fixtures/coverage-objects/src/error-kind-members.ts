import type { NonEmptyString } from "@easter-proven-ts/types";

export function describedEvalError(): NonEmptyString {
  const error = new EvalError("a");
  return error.name + error.message + error.toString();
}
export function describedRangeError(): NonEmptyString {
  const error = new RangeError("a");
  return error.name + error.message + error.toString();
}
export function describedReferenceError(): NonEmptyString {
  const error = new ReferenceError("a");
  return error.name + error.message + error.toString();
}
export function describedSyntaxError(): NonEmptyString {
  const error = new SyntaxError("a");
  return error.name + error.message + error.toString();
}
export function describedTypeError(): NonEmptyString {
  const error = new TypeError("a");
  return error.name + error.message + error.toString();
}
export function describedURIError(): NonEmptyString {
  const error = new URIError("a");
  return error.name + error.message + error.toString();
}
export function describedAggregateError(): NonEmptyString {
  const error = new AggregateError([], "a");
  return error.name + error.message + error.toString();
}
export function describedSuppressedError(): NonEmptyString {
  const error = new SuppressedError(1, 2, "a");
  return error.name + error.message + error.toString();
}
