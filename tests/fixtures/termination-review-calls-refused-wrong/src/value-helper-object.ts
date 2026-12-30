import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
function put(on: object, value: number): void { Reflect.set(on, "cost", value); }
export function run(): number { const item: Item = { cost: 1, name: "a" }; put(item, -1); return item.cost; }
