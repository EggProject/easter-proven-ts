import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function bothAbsent(flags: readonly boolean[]): PositiveOrZeroNumber {
  if (flags[0] || flags[1]) {
    return flags[0] === undefined && flags[1] === undefined ? -1 : 1;
  }
  return 1;
}
export function leftOfAnd(flags: readonly boolean[], flag: boolean): PositiveOrZeroNumber {
  return flags.length > 0 || (flags[0] && flag) === undefined ? 1 : -1;
}
export function rightDidNotRun(flags: readonly boolean[], flag: boolean): PositiveOrZeroNumber {
  return !flag && (flag && flags[0]) === undefined ? -1 : 1;
}
export function leftOfAndWrong(flags: readonly boolean[], flag: boolean): PositiveOrZeroNumber {
  return (flags[0] && flag) === undefined ? -1 : 1;
}
export function rightOfAndWrong(flags: readonly boolean[], flag: boolean): PositiveOrZeroNumber {
  return (flag && flags[0]) === undefined ? -1 : 1;
}
export function rightOfOrWrong(flags: readonly boolean[]): PositiveOrZeroNumber {
  return (flags[0] || flags[1]) === undefined ? -1 : 1;
}
export function rightOfNullishWrong(flags: readonly boolean[]): PositiveOrZeroNumber {
  return (flags[0] ?? flags[1]) === undefined ? -1 : 1;
}
