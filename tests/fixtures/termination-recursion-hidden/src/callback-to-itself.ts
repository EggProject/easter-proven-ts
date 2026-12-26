import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Self = (self: Self) => PositiveOrZeroNumber;
export function f(): PositiveOrZeroNumber { const again: Self = (self: Self): PositiveOrZeroNumber => self(self); return again(again); }
