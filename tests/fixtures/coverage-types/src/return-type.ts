import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function lowest(): PositiveOrZeroNumber {
  return 0;
}
export function price(): ReturnType<typeof lowest> {
  return lowest();
}

export function priceWrong(): ReturnType<typeof lowest> {
  return lowest() - 1;
}
