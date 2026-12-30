// The code of the package decides nothing about total, so the project believes nothing and tests the value.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { total } from "price-tools";

export function countOf(name: string): PositiveOrZeroNumber {
  const read: unknown = total(name);
  if (typeof read !== "number") throw new Error("no count");
  const count = Number(read);
  if (!Number.isFinite(count) || count < 0) throw new Error("wrong count");
  return count;
}
