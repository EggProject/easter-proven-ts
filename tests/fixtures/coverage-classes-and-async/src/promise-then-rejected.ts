import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

async function price(): Promise<PositiveOrZeroNumber> {
  return 1;
}
export function kept(): Promise<PositiveOrZeroNumber> {
  return price().then(
    (value: PositiveOrZeroNumber): PositiveOrZeroNumber => value,
    (): PositiveOrZeroNumber => 0,
  );
}
