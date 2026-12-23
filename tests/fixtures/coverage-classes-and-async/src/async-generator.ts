import type { NonNegative } from "@easter-proven-ts/types";

export async function* prices(): AsyncGenerator<NonNegative> {
  yield 1;
}

export async function* pricesWrong(): AsyncGenerator<NonNegative> {
  yield -1;
}
