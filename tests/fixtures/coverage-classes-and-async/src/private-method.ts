import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Item {
  #lowest(): PositiveOrZeroNumber {
    return 1;
  }
  lowest(): PositiveOrZeroNumber {
    return this.#lowest();
  }
  lowestWrong(): PositiveOrZeroNumber {
    return this.#lowest() - 2;
  }
}
