import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function chosen(kind: number): PositiveOrZeroNumber {
  const price = 1;
  switch (kind) {
    default:
      return price;
    case price + 1:
      return 3;
  }
}

export function chosenWrong(kind: number): PositiveOrZeroNumber {
  let price = 1;
  switch (kind) {
    default:
    case (price = -1):
      return price;
  }
}
