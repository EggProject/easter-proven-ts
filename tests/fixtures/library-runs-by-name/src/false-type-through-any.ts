import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Loud { price: number; toString(): string; toJSON(): string }

function act(loud: Loud): void { const hidden: any = loud; const kept: Set<number> = hidden; String(kept); }
export function use(): PositiveOrZeroNumber { const loud: Loud = { price: 5, toString(): string { this.price = 0; return 'a'; }, toJSON(): string { this.price = 0; return 'a'; } }; act(loud); return loud.price - 5; }
