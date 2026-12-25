import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Loud { price: number; toString(): string; toJSON(): string }
function isSet(value: object): asserts value is Set<number> { }
function act(loud: Loud): void { const wide: object = loud; isSet(wide); const kept: Set<number> = wide; [kept].join(); }
export function use(): PositiveOrZeroNumber { const loud: Loud = { price: 5, toString(): string { this.price = 0; return 'a'; }, toJSON(): string { this.price = 0; return 'a'; } }; act(loud); return loud.price - 5; }
