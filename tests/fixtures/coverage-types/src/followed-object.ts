import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box<Type> {
  value: Type;
  set(value: Type): void;
}

export function filled(boxes: readonly Box<PositiveOrZeroNumber>[]): void {
  for (const box of boxes) {
    box.set(1);
  }
}

export function filledWrong(boxes: readonly Box<PositiveOrZeroNumber>[]): void {
  for (const box of boxes) {
    box.set(-1);
  }
}

export function stored(prices: Record<"tea", PositiveOrZeroNumber>): void {
  prices.tea = 1;
}

export function storedWrong(prices: Record<"tea", PositiveOrZeroNumber>): void {
  prices.tea = -1;
}
