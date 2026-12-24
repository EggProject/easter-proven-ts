import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Prices extends Array<PositiveOrZeroNumber> {
  added(): void {
    this.push(-1);
  }
}
