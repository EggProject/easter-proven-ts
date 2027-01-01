import type { PositiveNumber } from "@easter-proven-ts/types";
export function run(): PositiveNumber { const at = { index: 1 }; Reflect.set(at, "index", -1); return at.index; }
