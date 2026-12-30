import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
class Shop { public cost: PositiveOrZeroNumber = 1; public run(): number { Object.defineProperty(this, "cost", { value: 2 }); return this.cost; } }
export function run(): number { return new Shop().run(); }
