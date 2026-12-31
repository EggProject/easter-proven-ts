import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly price: PositiveOrZeroNumber;
}

export function declaredWithAType(): number {
  const { price }: Item = { price: -1 };
  return price;
}

export function declaredElement(): number {
  const [price]: readonly PositiveOrZeroNumber[] = [-1];
  return price === undefined ? 0 : price;
}

export function declaredDefault(offer: { readonly price?: number }): number {
  const { price = -1 }: { readonly price?: PositiveOrZeroNumber } = {};
  return price;
}

export function declaredInALoop(): number {
  for (const { price } of [{ price: -1 }] as readonly Item[]) {
    return price;
  }
  return 0;
}
export function counterpart(offer: Item): PositiveOrZeroNumber {
  const { price }: Item = { price: 1 };
  const [first]: readonly PositiveOrZeroNumber[] = [2];
  return first === undefined ? price : first;
}
