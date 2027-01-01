import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function need(price: PositiveOrZeroNumber): number {
  return price;
}
function readerOf(price: number): () => number {
  return (): number => price;
}

export function calledWrong(): number {
  return readerOf(need(-1))();
}
export function called(): number {
  return readerOf(need(1))();
}
export function namedWrong(): object {
  class Local {
    [`${need(-1)}`](): number {
      return 1;
    }
  }
  return new Local();
}
export function named(): object {
  class Local {
    [`${need(1)}`](): number {
      return 1;
    }
  }
  return new Local();
}
