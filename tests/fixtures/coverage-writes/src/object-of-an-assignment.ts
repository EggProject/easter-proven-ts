import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Checked {
  price: PositiveOrZeroNumber;
}
interface Loose {
  price: number;
}
export function changedWrong(): PositiveOrZeroNumber {
  let kept: Checked;
  const other: Loose = (kept = { price: 1 });
  other.price = -1;
  return kept.price;
}
export function changedInAnObjectWrong(): PositiveOrZeroNumber {
  let kept: Checked;
  const held: { first: Loose; second: Loose } = { first: (kept = { price: 1 }), second: kept };
  held.first.price = -1;
  return kept.price;
}
export function changed(): PositiveOrZeroNumber {
  let kept: Checked;
  const other: Checked = (kept = { price: 1 });
  other.price = 2;
  return kept.price;
}
export function changedWithoutATypeWrong(): PositiveOrZeroNumber {
  let kept: Checked;
  const other = (kept = { price: 1 } as Loose);
  other.price = -1;
  return kept.price;
}
