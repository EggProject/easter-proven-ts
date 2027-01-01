import type { PositiveNumber } from "@easter-proven-ts/types";

// The function that is called comes from another call, whose argument has a condition of its own.
function adding(left: PositiveNumber): (right: number) => number { return (right: number): number => left + right; }
export function addsToALoss(): number { return adding(-1)(2); } // CP100
