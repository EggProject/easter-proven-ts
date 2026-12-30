import type { PositiveNumber } from "@easter-proven-ts/types";

class Held<Value> {
  #value: Value;

  public constructor(value: Value) {
    this.#value = value;
  }

  public get value(): Value {
    return this.#value;
  }
}

export function lowered(held: Held<number>): number {
  return held.value - 1;
}

export function madeWrong(): Held<PositiveNumber> {
  return new Held(-1);
}
