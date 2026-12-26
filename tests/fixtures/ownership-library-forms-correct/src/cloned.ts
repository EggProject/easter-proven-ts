import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: PositiveOrZeroNumber;
  sizes: PositiveOrZeroNumber[];
}
const saved: Item[] = [];
const shared: Item = { price: 5, sizes: [1] };
export function count(): number {
  return saved.length + shared.price;
}
function copyOf(item: Item): Item {
  return structuredClone(item);
}
export function copyStored(): Item {
  const own: Item = { price: 5, sizes: [1] };
  saved.push(structuredClone(own));
  own.price = 4;
  return own;
}
export function copyOfAPartStored(): Item {
  const own: Item = { price: 5, sizes: [1] };
  saved.push({ price: 1, sizes: structuredClone(own.sizes) });
  own.sizes.push(2);
  return own;
}
export function returnedCopyStored(): Item {
  const own: Item = { price: 5, sizes: [1] };
  saved.push(copyOf(own));
  own.price = 4;
  return own;
}
export function copyGivenOut(): Item {
  return structuredClone(shared);
}
