import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function* prices(): AsyncGenerator<number, number> {
  yield 1;
  return 2;
}
export async function returned(): Promise<PositiveOrZeroNumber> {
  const outcome = await prices().return(3);
  return outcome.value;
}
export async function thrown(): Promise<PositiveOrZeroNumber> {
  const outcome = await prices().throw(new Error("stopped"));
  return outcome.value;
}
