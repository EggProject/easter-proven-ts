import type { Contract } from "./internal";

/**
 * A real number greater than or equal to zero: finite (Infinity and NaN excluded); -0 is allowed because -0 === 0.
 */
type NonNegative = Contract<number, "Number.isFinite(n) && n >= 0">;

/**
 * A finite integer greater than zero.
 */
type PositiveInt = Contract<number, "Number.isInteger(n) && n > 0">;

/**
 * A string with at least one UTF-16 code unit.
 */
type NonEmptyString = Contract<string, "s.length > 0">;

/**
 * A number in the closed range [0, 100].
 */
type Percent = Contract<number, "n >= 0 && n <= 100">;

export type { NonEmptyString, NonNegative, Percent, PositiveInt };
