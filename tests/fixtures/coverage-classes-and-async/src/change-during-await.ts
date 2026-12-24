import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let price: number = 1;
export function lowered(): void {
  price = -1;
}
export async function read(pause: () => Promise<void>): Promise<PositiveOrZeroNumber> {
  if (Number.isFinite(price) && price >= 0) {
    await pause();
    return price;
  }
  return 0;
}
