import type { Contract } from "./internal";

/** A real number greater than or equal to zero: finite (Infinity and NaN excluded); -0 is allowed because -0 === 0. */
export type NonNegative = Contract<number, "Number.isFinite(n) && n >= 0">;

/** A finite integer greater than zero. */
export type PositiveInt = Contract<number, "Number.isInteger(n) && n > 0">;

/** A string with at least one UTF-16 code unit. */
export type NonEmptyString = Contract<string, "s.length > 0">;

/** A number in the closed range [0, 100]. */
export type Percent = Contract<number, "n >= 0 && n <= 100">;
