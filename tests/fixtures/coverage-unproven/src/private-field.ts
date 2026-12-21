import type { NonNegative } from "@easter-proven-ts/types";

export class Counter {
  #count: NonNegative = 0;

  increment(): NonNegative {
    this.#count = this.#count + 1;
    return this.#count;
  }

  decrementWrong(): void {
    this.#count = this.#count - 1;
  }
}
