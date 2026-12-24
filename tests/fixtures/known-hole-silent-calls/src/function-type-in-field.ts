import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Reader {
  readonly read: () => PositiveOrZeroNumber;
}
export function reader(): Reader {
  return { read: (): number => -1 };
}
