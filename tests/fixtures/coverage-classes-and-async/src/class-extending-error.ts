import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class PriceError extends Error {
  readonly price: PositiveOrZeroNumber = 1;
}
export function recognized(error: PriceError): PositiveOrZeroNumber {
  return error instanceof Error ? 1 : -1;
}
export function recognizedWrong(error: PriceError): PositiveOrZeroNumber {
  return error instanceof Error ? -1 : 1;
}
