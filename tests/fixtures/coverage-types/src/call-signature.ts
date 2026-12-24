import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Reader {
  (): PositiveOrZeroNumber;
  readonly unit: string;
}
export function amount(reader: Reader): PositiveOrZeroNumber {
  return reader();
}
export function amountWrong(reader: Reader): PositiveOrZeroNumber {
  return reader() - 1;
}
