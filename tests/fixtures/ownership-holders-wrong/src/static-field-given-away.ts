import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Weak {
  price: number;
}
class Shop {
  static readonly kept: { price: PositiveOrZeroNumber } = { price: 1 };
  static readonly plain: Weak = { price: 1 };
}

export function given(): Weak {
  return Shop.plain;
}
export function givenWrong(): Weak {
  return Shop.kept;
}

namespace Store {
  export const kept: { price: PositiveOrZeroNumber } = { price: 1 };
  export const plain: Weak = { price: 1 };
}

export function givenOfANamespace(): Weak {
  return Store.plain;
}
export function givenOfANamespaceWrong(): Weak {
  return Store.kept;
}
