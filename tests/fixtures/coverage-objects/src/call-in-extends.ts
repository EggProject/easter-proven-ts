import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function baseOf(price: PositiveOrZeroNumber): new () => object {
  return class {
    readonly price = price;
  };
}

export function wrong(): object {
  class Local extends baseOf(-1) {}
  return new Local();
}

export function correct(): object {
  class Local extends baseOf(1) {}
  return new Local();
}
