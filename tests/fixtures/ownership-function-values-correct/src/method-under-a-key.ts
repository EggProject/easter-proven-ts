import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Fixed {
  readonly weight: number;
}
export class Comparing {
  sum(first: Fixed, second: Fixed): number {
    return first.weight + second.weight;
  }
  difference(first: Fixed, second: Fixed): number {
    return first.weight - second.weight;
  }
}
export function compared(comparing: Comparing, key: "sum" | "difference", item: Fixed): number {
  return comparing[key](item, item);
}
