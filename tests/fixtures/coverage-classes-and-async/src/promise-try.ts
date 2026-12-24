import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export async function read(): Promise<PositiveOrZeroNumber> {
  return Promise.try((): PositiveOrZeroNumber => 1);
}
