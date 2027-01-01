import type { PositiveNumber } from "@easter-proven-ts/types";
type L = readonly number[];
declare const other: { b: L };
export function shorthand(b: L): PositiveNumber { ({ b } = other); return b.length + 1; }
export function again(b: L): PositiveNumber { [b] = [other.b]; return b.length + 1; }
export function plain(b: L): PositiveNumber { b = other.b; return b.length + 1; }
export function loop(b: L): PositiveNumber { for (b of [other.b]) { void b; } return b.length + 1; }
