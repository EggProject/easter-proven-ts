import type { Contract } from "./internal";

/**
 * An integer greater than zero and at most 2^53 - 1: above it a number cannot represent every integer (9007199254740992 + 1 === 9007199254740992).
 */
type PositiveInteger = Contract<
  number,
  "Number.isInteger(value) && value > 0 && value <= 9007199254740991"
>;

/**
 * An integer greater than or equal to zero and at most 2^53 - 1; -0 is allowed because -0 === 0.
 */
type PositiveOrZeroInteger = Contract<
  number,
  "Number.isInteger(value) && value >= 0 && value <= 9007199254740991"
>;

/**
 * An integer less than zero and at least -(2^53 - 1).
 */
type NegativeInteger = Contract<
  number,
  "Number.isInteger(value) && value < 0 && value >= -9007199254740991"
>;

/**
 * An integer less than or equal to zero and at least -(2^53 - 1); -0 is allowed because -0 === 0.
 */
type NegativeOrZeroInteger = Contract<
  number,
  "Number.isInteger(value) && value <= 0 && value >= -9007199254740991"
>;

/**
 * A number greater than zero: finite (Infinity and NaN excluded).
 */
type PositiveNumber = Contract<number, "Number.isFinite(value) && value > 0">;

/**
 * A number greater than or equal to zero: finite (Infinity and NaN excluded); -0 is allowed because -0 === 0.
 */
type PositiveOrZeroNumber = Contract<number, "Number.isFinite(value) && value >= 0">;

/**
 * A number less than zero: finite (-Infinity and NaN excluded).
 */
type NegativeNumber = Contract<number, "Number.isFinite(value) && value < 0">;

/**
 * A number less than or equal to zero: finite (-Infinity and NaN excluded); -0 is allowed because -0 === 0.
 */
type NegativeOrZeroNumber = Contract<number, "Number.isFinite(value) && value <= 0">;

/**
 * A string with at least one UTF-16 code unit.
 */
type NonEmptyString = Contract<string, "value.length > 0">;

/**
 * A number in the closed range [0, 100].
 */
type Percent = Contract<number, "value >= 0 && value <= 100">;

/**
 * Marks a parameter that takes ownership of its argument: the function may keep, store or return the value, and the caller cannot use the variable it passed afterwards. A parameter without it borrows its argument for the call. On the this parameter of a method (`close(this: Owned<Counter>)`) it takes ownership of the receiver. It is written only on the type annotation of a parameter; anywhere else @easter-proven-ts/plugin reports CP404.
 *
 * TypeScript sees Value itself; @easter-proven-ts/plugin reads the marker from the parameter's type annotation.
 */
type Owned<Value> = Value;

export type {
  NegativeInteger,
  NegativeNumber,
  NegativeOrZeroInteger,
  NegativeOrZeroNumber,
  NonEmptyString,
  Owned,
  Percent,
  PositiveInteger,
  PositiveNumber,
  PositiveOrZeroInteger,
  PositiveOrZeroNumber,
};
