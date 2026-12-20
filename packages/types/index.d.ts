import type { Contract } from "./internal";

/** A number that is greater than or equal to zero (Infinity included, NaN excluded). */
export type NonNegative = Contract<number, "n >= 0">;

/** A finite integer greater than zero. */
export type PositiveInt = Contract<number, "Number.isInteger(n) && n > 0">;

/** A string with at least one UTF-16 code unit. */
export type NonEmptyString = Contract<string, "s.length > 0">;

/** A number in the closed range [0, 100]. */
export type Percent = Contract<number, "n >= 0 && n <= 100">;
