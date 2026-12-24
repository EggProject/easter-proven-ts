import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Reader {
  read(): PositiveOrZeroNumber;
}
export function amount(reader: Reader): PositiveOrZeroNumber {
  return reader.read();
}
export function amountWrong(reader: Reader): PositiveOrZeroNumber {
  return reader.read() - 1;
}
