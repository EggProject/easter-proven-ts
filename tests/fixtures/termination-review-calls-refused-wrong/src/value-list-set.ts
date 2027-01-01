import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
export function run(): number { const list: PositiveOrZeroNumber[] = [1]; Reflect.set(list, 0, -1); return list[0] ?? 0; }
