import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function read(): Promise<PositiveOrZeroNumber> {
  const { promise, resolve } = Promise.withResolvers<PositiveOrZeroNumber>();
  resolve(1);
  return promise;
}
