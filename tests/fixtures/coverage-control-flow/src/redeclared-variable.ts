import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function otherVariable(): PositiveOrZeroNumber {
  var last = 1;
  for (const price of [-1, -2]) {
    var other = price;
  }
  return last;
}
export function targetOfALoopWrong(): PositiveOrZeroNumber {
  var last = 1;
  for (var last of [-1]) {
  }
  return last;
}
export function parameterWrong(price: number): PositiveOrZeroNumber {
  if (price !== 1) {
    return 1;
  }
  for (var price of [-1]) {
  }
  return price === 1 ? 1 : -1;
}
export function inWhileWrong(count: number): PositiveOrZeroNumber {
  var last = 1;
  while (count > 0) {
    var last = -1;
    count = 0;
  }
  return last;
}
export function inTryWrong(): PositiveOrZeroNumber {
  var last = 1;
  try {
    var last = -1;
    throw new Error("stop");
  } catch {
    return last;
  }
}
export function patternWrong(): PositiveOrZeroNumber {
  var last = 1;
  for (var [last] of [[-1]]) {
  }
  return last;
}
export function loopWithBreakWrong(): PositiveOrZeroNumber {
  var last = 1;
  for (var last of [-1]) {
    break;
  }
  return last;
}
export function nameOfAForInWrong(): PositiveOrZeroNumber {
  var name = "a";
  for (var name in { b: 1 }) {
  }
  return name === "a" ? 1 : -1;
}
