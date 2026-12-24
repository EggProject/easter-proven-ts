import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const price = async (): Promise<PositiveOrZeroNumber> => 1;
export const priceWrong = async (): Promise<PositiveOrZeroNumber> => -1;
