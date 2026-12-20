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

export type { NonEmptyString, NonNegative, Percent, PositiveInt };
