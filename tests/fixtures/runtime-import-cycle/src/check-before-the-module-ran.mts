import type { PositiveNumber } from "@easter-proven-ts/types";
import { shown } from "./calls-in-a-cycle.mjs";

interface Part {
  readonly size: number;
  readonly next?: Part;
}

export function sizeOf(part: Part): number {
  return part.size;
}

export function counted(prices: readonly PositiveNumber[]): number {
  return prices.length;
}

export function timeOf(day: Date): number {
  return day.getTime();
}

export function shouted(name: Uppercase<string>): string {
  return name;
}

export default { counted, shouted, shown, sizeOf, timeOf };
