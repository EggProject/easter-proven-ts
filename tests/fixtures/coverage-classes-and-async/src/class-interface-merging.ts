import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Sprite {
  readonly price: PositiveOrZeroNumber = 1;
  height(): PositiveOrZeroNumber {
    return 1;
  }
}
interface Sprite {
  readonly fee?: PositiveOrZeroNumber;
  height(): PositiveOrZeroNumber;
}
export function height(sprite: Sprite): PositiveOrZeroNumber {
  return sprite.height();
}
export function heightWrong(sprite: Sprite): PositiveOrZeroNumber {
  return sprite.height() - 1;
}
export function fee(sprite: Sprite): PositiveOrZeroNumber {
  if (sprite.fee === undefined) {
    return 0;
  }
  return sprite.fee;
}
export function feeWrong(sprite: Sprite): PositiveOrZeroNumber {
  if (sprite.fee === undefined) {
    return 0;
  }
  return sprite.fee - 1;
}
