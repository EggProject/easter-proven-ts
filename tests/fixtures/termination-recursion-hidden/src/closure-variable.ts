import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

let run: () => void = (): void => {};
export function f(): PositiveOrZeroNumber { run = (): void => { run(); }; run(); return 1; }
