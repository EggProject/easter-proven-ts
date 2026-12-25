import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box {
  price: number;
}
interface FixedBox {
  readonly price: number;
}

export function unchanged(values: readonly number[]): PositiveOrZeroNumber {
  const boxes = values.map((_value: number): FixedBox => ({ price: 5 }));
  console.log("between the call and the read");
  const first = boxes[0];
  return first === undefined ? 0 : first.price;
}
export function changedWrong(values: readonly number[]): PositiveOrZeroNumber {
  const boxes = values.map((_value: number): Box => ({ price: 5 }));
  const first = boxes[0];
  if (first === undefined) {
    return 0;
  }
  first.price = -1;
  const again = boxes[0];
  return again === undefined ? 0 : again.price;
}
export function changedInLoopWrong(
  values: readonly number[],
): PositiveOrZeroNumber {
  const boxes = values.map((_value: number): Box => ({ price: 5 }));
  for (const box of boxes) {
    box.price = -1;
  }
  let last = 0;
  for (const box of boxes) {
    last = box.price;
  }
  return last;
}
export function changedByCallbackWrong(
  values: readonly number[],
  box: Box,
): PositiveOrZeroNumber {
  if (!(box.price >= 0 && box.price < 9)) {
    return 0;
  }
  const copy = values.map((_value: number): number => {
    box.price = -1;
    return 1;
  });
  return copy.length > 0 ? box.price : 0;
}
