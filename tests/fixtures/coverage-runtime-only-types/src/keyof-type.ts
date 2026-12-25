import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
  readonly fee: PositiveOrZeroNumber;
}
export function field(name: keyof Item): string {
  return name === "price" || name === "fee" ? "known" : "impossible";
}
