import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
const mark = Symbol("mark");
export function run(): number { const item: { [mark]: PositiveOrZeroNumber } = { [mark]: 1 }; Reflect.set(item, mark, -1); return item[mark]; }
