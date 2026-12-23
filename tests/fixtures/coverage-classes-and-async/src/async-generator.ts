import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export async function* prices(): AsyncGenerator<PositiveOrZeroNumber> {
  yield 1;
}

export async function* pricesWrong(): AsyncGenerator<PositiveOrZeroNumber> {
  yield -1;
}
