import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Jumpable {
  height(): PositiveOrZeroNumber {
    return 1;
  }
}
class Sprite {
  readonly price: PositiveOrZeroNumber = 1;
}
interface Sprite extends Jumpable {
  readonly fee: PositiveOrZeroNumber;
}
export function height(sprite: Sprite): PositiveOrZeroNumber {
  return sprite.height();
}
export function heightWrong(sprite: Sprite): PositiveOrZeroNumber {
  return sprite.height() - 1;
}
export function fee(sprite: Sprite): PositiveOrZeroNumber {
  return sprite.fee;
}
export function feeWrong(sprite: Sprite): PositiveOrZeroNumber {
  return sprite.fee - 1;
}
