import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function baseOf(price: PositiveOrZeroNumber): new () => object {
  return price === 0 ? Object : Array;
}

export function wrong(): object {
  class Local extends baseOf(-1) {}
  return new Local();
}

export function correct(): object {
  class Local extends baseOf(1) {}
  return new Local();
}
