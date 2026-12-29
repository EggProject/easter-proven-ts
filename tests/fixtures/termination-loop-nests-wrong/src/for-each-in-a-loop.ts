import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function forEachInALoop(all: readonly number[], size: PositiveOrZeroInteger): void {
  for (let one = 0; one < 2; one++) {
    all.forEach((): void => {
      let at = 0;
      while (at < size) {
        void at;
      }
    });
  }
}
export const probe = (): void => forEachInALoop([1], 2);
