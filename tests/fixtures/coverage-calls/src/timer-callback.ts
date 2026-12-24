import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

function store(_price: PositiveOrZeroNumber): void {}
export function later(): void {
  setTimeout((): void => {
    store(1);
  }, 1);
}
export function laterWrong(): void {
  setTimeout((): void => {
    store(-1);
  }, 1);
}
