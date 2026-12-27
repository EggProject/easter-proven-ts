import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Priced {
  price: PositiveOrZeroNumber;
}
interface Rule {
  check(priced: Priced): boolean;
}
export class Low implements Rule {
  check(priced: Priced): boolean {
    return priced.price < 5;
  }
}
export function allows(rules: readonly Rule[], priced: Priced): boolean {
  for (const rule of rules) {
    if (!rule.check(priced)) {
      return false;
    }
  }
  return true;
}
