import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function keeper(): (price: PositiveOrZeroNumber) => PositiveOrZeroNumber {
  return (price: PositiveOrZeroNumber): PositiveOrZeroNumber => {
    return price;
  };
}
export function kept(): PositiveOrZeroNumber {
  return keeper()(1);
}
export function keptWrong(): PositiveOrZeroNumber {
  return keeper()(-1);
}
