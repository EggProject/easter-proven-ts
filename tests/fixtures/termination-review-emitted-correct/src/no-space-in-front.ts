import type { PositiveInteger } from "@easter-proven-ts/types";
export function one(): PositiveInteger { return(1); }
export const two = (): PositiveInteger =>(1);
export function three(list: readonly number[]): number { let last = 0; for (const one of(list)) { last = one; } return last; }
export function four(list: readonly number[]): number[] { return[...list]; }
export function* five(list: readonly number[]): Generator<number, void> { yield*(list); }
export function six(list: ReadonlySet<number>): number { let last = 0; if (list.size > 5) { last = 1; } else(list).forEach((value: number): void => { last = value; }); return last; }
export default { five, four, six, three, two };
