import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export async function read(): Promise<number> {
  const { promise, resolve } = Promise.withResolvers<PositiveOrZeroNumber>();
  resolve(-1);
  return await promise;
}
