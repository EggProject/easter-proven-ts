import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box {
  name: string;
  price: number;
}
interface FixedBox {
  readonly name: string;
  readonly price: number;
}

const isSmall = (value: number): boolean => value >= 0 && value < 9;

export function spreadCopy(values: number[]): PositiveOrZeroNumber {
  if (!values.every((value: number): boolean => value >= 0 && value < 9)) {
    return 0;
  }
  const copy = [...values];
  let last = 0;
  for (const value of copy) {
    last = value;
  }
  return last;
}
export function spreadCopyWrong(values: number[]): PositiveOrZeroNumber {
  const copy = [...values];
  values.fill(5);
  if (!values.every((value: number): boolean => value >= 0 && value < 9)) {
    return 0;
  }
  let last = 0;
  for (const value of copy) {
    last = value;
  }
  return last;
}
export function mapCopyWrong(values: number[]): PositiveOrZeroNumber {
  const copy = values.map((value: number): number => value);
  values.fill(5);
  if (!values.every((value: number): boolean => value >= 0 && value < 9)) {
    return 0;
  }
  const first = copy[0];
  return first === undefined ? 0 : first;
}
export function filterCopyWrong(values: number[]): PositiveOrZeroNumber {
  const copy = values.filter((value: number): boolean => value !== 7);
  values.fill(5);
  if (!values.every((value: number): boolean => value >= 0 && value < 9)) {
    return 0;
  }
  const first = copy[0];
  return first === undefined ? 0 : first;
}
export function sortedCopyWrong(values: number[]): PositiveOrZeroNumber {
  const copy = values.toSorted(
    (left: number, right: number): number => left - right,
  );
  values.fill(5);
  if (!values.every((value: number): boolean => value >= 0 && value < 9)) {
    return 0;
  }
  const first = copy[0];
  return first === undefined ? 0 : first;
}
export function capturedField(
  prices: readonly number[],
  box: Box,
): PositiveOrZeroNumber {
  const before = box.name;
  const copy = prices.map((_price: number): string => box.name);
  box.name = "new";
  const first = copy[0];
  return first === undefined || first === before ? 1 : -1;
}
export function capturedFieldWrong(
  prices: readonly number[],
  box: Box,
): PositiveOrZeroNumber {
  const copy = prices.map((_price: number): string => box.name);
  box.name = "new";
  const first = copy[0];
  return first === undefined || first === box.name ? 1 : -1;
}
export function filteredByFieldWrong(
  prices: readonly number[],
  box: Box,
): PositiveOrZeroNumber {
  const copy = prices.filter(
    (_price: number): boolean => box.price >= 0 && box.price < 9,
  );
  box.price = -1;
  const first = copy[0];
  return first === undefined ? 0 : box.price;
}
export function everyByFieldWrong(
  prices: readonly number[],
  box: Box,
): PositiveOrZeroNumber {
  const areSmall = prices.every(
    (_price: number): boolean => box.price >= 0 && box.price < 9,
  );
  box.price = -1;
  const first = prices[0];
  return first === undefined || !areSmall ? 0 : box.price;
}
export function readonlyFields(
  boxes: readonly FixedBox[],
  box: FixedBox,
): PositiveOrZeroNumber {
  const names = boxes.map((_box: FixedBox): string => box.name);
  const small = boxes.filter(
    (current: FixedBox): boolean => current.price >= 0 && current.price < 9,
  );
  console.log("between the call and the read");
  const name = names[0];
  const first = small[0];
  if (name !== undefined && name !== box.name) {
    return -1;
  }
  return first === undefined ? 0 : first.price;
}
export function ownPureCall(boxes: readonly Box[]): PositiveOrZeroNumber {
  const small = boxes.filter(
    (box: Box): boolean => box.price >= 0 && box.price < 9,
  );
  isSmall(4);
  const first = small[0];
  return first === undefined ? 0 : first.price;
}
