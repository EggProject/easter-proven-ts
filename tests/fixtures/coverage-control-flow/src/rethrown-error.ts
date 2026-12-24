import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rethrown(run: () => PositiveOrZeroNumber): PositiveOrZeroNumber {
  try {
    return run();
  } catch (error: unknown) {
    throw error;
  }
}
export function rethrownWrong(run: () => PositiveOrZeroNumber): PositiveOrZeroNumber {
  try {
    return run() - 1;
  } catch (error: unknown) {
    throw error;
  }
}
