import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Counted {
  readonly count: PositiveOrZeroNumber;
}
interface Item {
  price: PositiveOrZeroNumber;
}
export function duringACall(item: Item, view: Counted, change: () => void): void {
  const before = view.count;
  change();
  item.price = view.count === before ? 1 : -1;
}
export async function duringAnAwait(view: Counted, pause: () => Promise<void>): Promise<number> {
  const item: Item = { price: 1 };
  const before = view.count;
  await pause();
  item.price = view.count === before ? 1 : -1;
  return item.price;
}
export function ofAnElement(item: Item, counts: readonly PositiveOrZeroNumber[], change: () => void): void {
  const before = counts[0];
  if (before === undefined) {
    return;
  }
  change();
  item.price = counts[0] === before ? 1 : -1;
}
export function withoutACall(item: Item, view: Counted): void {
  const before = view.count;
  item.price = view.count === before ? 1 : -1;
}
