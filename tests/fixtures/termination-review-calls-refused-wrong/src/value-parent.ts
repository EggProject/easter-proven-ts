import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
interface Item { cost: PositiveOrZeroNumber; name: string }
interface Offer { discount?: PositiveOrZeroNumber }
const key: string = String("cost");
export function run(): number { const offer: Offer = {}; Object.setPrototypeOf(offer, { discount: -1 }); return offer.discount ?? 0; }
