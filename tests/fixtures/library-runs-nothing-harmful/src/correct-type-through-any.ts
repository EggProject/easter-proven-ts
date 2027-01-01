import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Loud { price: number }

function act(loud: Loud): void { const hidden: any = loud; const kept: Loud = hidden; String(kept); }
export function use(): PositiveOrZeroNumber { const loud: Loud = { price: 5 }; act(loud); return loud.price - 5; }
