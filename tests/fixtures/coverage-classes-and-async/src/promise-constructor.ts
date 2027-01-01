import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(): Promise<PositiveOrZeroNumber> {
  return new Promise<PositiveOrZeroNumber>((resolve: (value: PositiveOrZeroNumber) => void): void => {
    resolve(1);
  });
}
export function priceWrong(): Promise<PositiveOrZeroNumber> {
  return new Promise<PositiveOrZeroNumber>((resolve: (value: PositiveOrZeroNumber) => void): void => {
    resolve(-1);
  });
}
export function rejected(): Promise<void> {
  return new Promise<void>((_resolve: () => void, reject: (reason: unknown) => void): void => {
    reject(new Error("closed"));
  });
}
