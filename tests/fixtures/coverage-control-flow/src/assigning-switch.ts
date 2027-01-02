import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function rate(kind: "low" | "high"): PositiveOrZeroNumber {
  let result = 0;
  switch (kind) {
    case "low":
      result = 1;
      break;
    default:
      result = 2;
  }
  return result;
}
export function rateWrong(kind: string): PositiveOrZeroNumber {
  let result = 0;
  switch (kind) {
    case "low":
      result = 1;
      break;
    case "middle":
      result = -1;
      break;
    default:
      result = 2;
  }
  return result;
}
export function keptOrZero(amount: PositiveOrZeroNumber, kind: string): PositiveOrZeroNumber {
  let result: number = amount;
  switch (kind) {
    case "zero":
      result = 0;
      break;
    default:
      result = amount;
  }
  return result;
}
// The first case falls through, so the second one starts with its value.
export function fallingThrough(count: number): PositiveOrZeroNumber {
  let result = 1;
  switch (count) {
    case 1:
      result = -1;
    case 2:
      result = result * result;
      break;
    default:
  }
  return result;
}
export function fallingThroughWrong(count: number): PositiveOrZeroNumber {
  let result = 1;
  switch (count) {
    case 1:
      result = -1;
    case 2:
      result = result * 2;
      break;
    default:
  }
  return result;
}
// The default clause stands first, but it runs only when no case matches, and falls through.
export function defaultFirst(count: number): PositiveOrZeroNumber {
  let result = 0;
  switch (count) {
    default:
      result = -1;
    case 1:
      result = result + 1;
      break;
    case 2:
      result = 5;
  }
  return result;
}
export function defaultFirstWrong(count: number): PositiveOrZeroNumber {
  let result = 0;
  switch (count) {
    default:
      result = -2;
    case 1:
      result = result + 1;
      break;
    case 2:
      result = 5;
  }
  return result;
}
export function inALoop(counts: readonly number[]): PositiveOrZeroNumber {
  let result = 0;
  for (const count of counts) {
    switch (count) {
      case 0:
        continue;
      case 1:
        result = 1;
        break;
      default:
        result = 2;
    }
  }
  return result;
}
export function inALoopWrong(counts: readonly number[]): PositiveOrZeroNumber {
  let result = 0;
  for (const count of counts) {
    switch (count) {
      case 0:
        continue;
      case 1:
        result = -1;
        break;
      default:
        result = 2;
    }
  }
  return result;
}
