import type { NonNegative } from "@easter-proven-ts/types";

export function counted(prices: readonly NonNegative[]): NonNegative {
  let count = 0;
  const add = (): void => {
    count = count + 1;
  };
  for (const price of prices) {
    if (price > 0) {
      add();
    }
  }
  return count;
}
