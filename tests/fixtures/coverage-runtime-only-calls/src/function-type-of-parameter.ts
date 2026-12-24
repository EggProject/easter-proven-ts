import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const store: (value: number) => string = (value: PositiveOrZeroNumber): string => String(value >= 0);
