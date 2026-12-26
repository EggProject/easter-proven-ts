import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Item {
  price: number;
}
const saved: Item[] = [];
export function zero(): void {
  for (const item of saved) {
    item.price = 0;
  }
}
export function copyUsedAfterItIsStored(): number {
  const own: Item = { price: 5 };
  const copy = structuredClone(own);
  saved.push(copy);
  return copy.price;
}
export function originalStoredBesideItsCopy(): number {
  const own: Item = { price: 5 };
  saved.push(structuredClone(own), own);
  return own.price;
}
