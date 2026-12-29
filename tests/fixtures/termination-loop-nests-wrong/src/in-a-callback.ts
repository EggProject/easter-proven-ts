import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

export function inACallback(
  all: readonly number[],
  size: PositiveOrZeroInteger,
): readonly number[] {
  return all.map((value: number): number => {
    let at = 0;
    while (at < size) {
      void value;
    }
    return at;
  });
}
export const probe = (): unknown => inACallback([1], 2);
