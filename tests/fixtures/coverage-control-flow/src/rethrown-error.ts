import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rethrown(run: () => PositiveOrZeroNumber): PositiveOrZeroNumber {
  let found = -1;
  try {
    found = run();
  } catch (error: unknown) {
    throw error instanceof Error ? error : new Error("unexpected value", { cause: error });
  }
  return found;
}
export function rethrownWrong(run: () => PositiveOrZeroNumber, isKnown: boolean): PositiveOrZeroNumber {
  try {
    return run();
  } catch (error: unknown) {
    if (isKnown) {
      return -1;
    }
    throw error instanceof Error ? error : new Error("unexpected value", { cause: error });
  }
}
