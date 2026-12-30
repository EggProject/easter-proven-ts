import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
export function run(): number { const all: Record<string, PositiveOrZeroNumber> = {}; Object.defineProperty(all, "a", { value: -1 }); return all["a"] ?? 0; }
