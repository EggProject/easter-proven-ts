import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Loud { price: number; toString(): string; toJSON(): string }
function cast<T>(value: unknown): T { return value as T; }
function act(loud: Loud): void { const kept: Set<number> = cast<Set<number>>(loud); const text = `${kept}`; }
export function use(): PositiveOrZeroNumber { const loud: Loud = { price: 5, toString(): string { this.price = 0; return 'a'; }, toJSON(): string { this.price = 0; return 'a'; } }; act(loud); return loud.price - 5; }
