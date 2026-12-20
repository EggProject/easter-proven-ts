import type { Contract } from "./internal";

/**
 * A real number greater than or equal to zero: finite (Infinity and NaN excluded); -0 is allowed because -0 === 0.
 */
type NonNegative = Contract<number, "Number.isFinite(value) && value >= 0">;

/**
 * A finite integer greater than zero.
 */
type PositiveInt = Contract<number, "Number.isInteger(value) && value > 0">;

/**
 * A string with at least one UTF-16 code unit.
 */
type NonEmptyString = Contract<string, "value.length > 0">;

/**
 * A number in the closed range [0, 100].
 */
type Percent = Contract<number, "value >= 0 && value <= 100">;

/**
 * Marks a parameter that takes ownership of its argument: the function may keep, store or return the value, and the caller cannot use the variable it passed afterwards. A parameter without it borrows its argument for the call.
 *
 * TypeScript sees Value itself; @easter-proven-ts/plugin reads the marker from the parameter's type annotation.
 */
type Owned<Value> = Value;

export type { NonEmptyString, NonNegative, Owned, Percent, PositiveInt };
