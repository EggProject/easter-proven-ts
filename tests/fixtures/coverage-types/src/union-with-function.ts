import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

declare function remember<State>(initial: State | (() => State)): State;

export function kept(price: PositiveOrZeroNumber): void {
  remember<PositiveOrZeroNumber>(price);
}
export function keptWrong(price: number): void {
  remember<PositiveOrZeroNumber>(price);
}
export function made(price: PositiveOrZeroNumber): PositiveOrZeroNumber | (() => PositiveOrZeroNumber) {
  return price;
}
export function madeWrong(price: number): PositiveOrZeroNumber | (() => PositiveOrZeroNumber) {
  return price;
}
