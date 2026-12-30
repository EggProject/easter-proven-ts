import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
export function run(): number { const list: PositiveOrZeroNumber[] = [1]; Reflect.set(list, "length", 3); return list[2] === undefined ? -1 : list[2]; }
