import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function price(
  _count: number,
  amount: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return amount;
}

export function priced(): PositiveOrZeroNumber {
  const counts: [number] = [1];
  return price(...counts, 2);
}

export function pricedWrong(): PositiveOrZeroNumber {
  const counts: [number] = [1];
  return price(...counts, -1);
}
