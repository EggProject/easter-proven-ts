import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
function look(kept: number[]): PositiveOrZeroNumber { let last: PositiveOrZeroNumber = 0; kept.forEach((one: PositiveOrZeroNumber): void => { last = one; }); return last; }
export function use(): PositiveOrZeroNumber { const kept: number[] = [1]; kept['forEach'] = ((visit: (one: number, index: number, all: number[]) => void): void => { visit(-5, 0, []); }); return look(kept); }
