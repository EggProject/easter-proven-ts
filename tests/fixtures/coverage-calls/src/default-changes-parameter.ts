import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function loweredWrong(
  price: PositiveOrZeroNumber,
  lower: () => void = (): void => {
    price = -1;
  },
): PositiveOrZeroNumber {
  const before = price;
  lower();
  return price === before ? 1 : -1;
}

export function loweredResultWrong(
  price: PositiveOrZeroNumber,
  lower: () => void = (): void => {
    price = -1 as PositiveOrZeroNumber;
  },
): PositiveOrZeroNumber {
  lower();
  return price;
}

export function lengthenedWrong(
  name: string,
  lengthen: () => void = (): void => {
    name += "a";
  },
): PositiveOrZeroNumber {
  const before = name;
  lengthen();
  return name === before ? 1 : -1;
}

export function raisedWrong(
  count: bigint,
  raise: () => void = (): void => {
    count += 1n;
  },
): PositiveOrZeroNumber {
  const before = Number(count);
  raise();
  return Number.isFinite(before) && Number(count) !== before ? -1 : 1;
}
