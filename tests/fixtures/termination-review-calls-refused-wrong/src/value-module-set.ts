import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
const item: Item = { cost: 1, name: "a" };
export function run(): number { Reflect.set(item, "cost", -1); return item.cost; }
