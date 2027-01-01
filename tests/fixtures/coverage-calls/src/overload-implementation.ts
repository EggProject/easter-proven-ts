import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function amount(kind: "tea"): PositiveOrZeroNumber;
function amount(kind: "milk"): PositiveOrZeroNumber;
function amount(kind: "tea" | "milk"): number {
  return kind === "tea" ? 1 : -1;
}
export function milkPrice(): number {
  const price: PositiveOrZeroNumber = amount("milk");
  return price;
}
function count(kind: "tea"): PositiveOrZeroNumber;
function count(kind: "milk"): number;
function count(kind: "tea" | "milk"): PositiveOrZeroNumber {
  return kind === "tea" ? 1 : 2;
}
export function teaCount(): PositiveOrZeroNumber {
  return count("tea");
}
