import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
export function run(): number { const item: Item = { cost: 1, name: "a" }; Reflect.set(item as object, "cost", -1); return item.cost; }
