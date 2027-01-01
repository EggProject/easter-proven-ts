import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import * as tools from "price-tools";

const all: { countOf(name: string): number } = tools;

export function next(name: string): PositiveOrZeroNumber {
  return all.countOf(name) > 5 ? 0 : 1;
}
