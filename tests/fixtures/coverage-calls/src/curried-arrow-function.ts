import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Change = (price: PositiveOrZeroNumber) => PositiveOrZeroNumber;

export const halving = (): Change => (price: PositiveOrZeroNumber): PositiveOrZeroNumber => price / 2;
export const loweringWrong = (): Change => (price: PositiveOrZeroNumber): PositiveOrZeroNumber => price - 1;
