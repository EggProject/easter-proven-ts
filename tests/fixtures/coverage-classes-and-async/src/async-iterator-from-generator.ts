import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function* prices(): AsyncGenerator<PositiveOrZeroNumber> {
  yield 1;
}
export async function first(): Promise<PositiveOrZeroNumber> {
  const outcome = await prices().next();
  return outcome.done === true ? 0 : outcome.value;
}
