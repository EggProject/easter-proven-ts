import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
declare global { interface SharedPrice { price: PositiveOrZeroNumber } }
export const wrong: PositiveOrZeroNumber = -1;
