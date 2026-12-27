import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Configuration {
  readonly address: string;
}
export async function both(
  get: (configuration: Configuration, path: string) => Promise<number>,
  configuration: Configuration,
): Promise<number> {
  const [first, second] = await Promise.all([
    get(configuration, "first"),
    get(configuration, "second"),
  ]);
  return first + second;
}
