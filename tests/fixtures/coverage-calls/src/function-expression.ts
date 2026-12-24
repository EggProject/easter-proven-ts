import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const doubled = function (value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) * 2;
};
const doubledWrong = function (value: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return Math.min(value, 100) - 2;
};
export function called(): PositiveOrZeroNumber {
  return doubled(1);
}
export function calledWrong(): PositiveOrZeroNumber {
  return doubledWrong(1);
}
