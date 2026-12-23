import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Counter {
  #count: PositiveOrZeroNumber = 0;

  increment(): PositiveOrZeroNumber {
    this.#count = this.#count + 1;
    return this.#count;
  }

  decrementWrong(): void {
    this.#count = this.#count - 1;
  }
}
