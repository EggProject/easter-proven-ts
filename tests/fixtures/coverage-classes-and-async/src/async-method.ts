import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  async price(): Promise<PositiveOrZeroNumber> {
    return 1;
  }
  async priceWrong(): Promise<PositiveOrZeroNumber> {
    return -1;
  }
}
