import type { Percent } from "@easter-proven-ts/types";

export function chance(): Percent {
  return Math.random() * 100;
}

export function chanceWrong(): Percent {
  return Math.random() * 100 - 1;
}

export function differentWrong(): Percent {
  return Math.random() - Math.random();
}
