import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function f(): Promise<PositiveOrZeroNumber> { return Promise.resolve(1).then((value: number): Promise<PositiveOrZeroNumber> => f()); }
