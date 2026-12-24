import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export function halved(): Promise<PositiveOrZeroNumber> {
  return price().then((value: PositiveOrZeroNumber): PositiveOrZeroNumber => value / 2);
}
export function halvedWrong(): Promise<PositiveOrZeroNumber> {
  return price().then((value: PositiveOrZeroNumber): PositiveOrZeroNumber => value - 2);
}
