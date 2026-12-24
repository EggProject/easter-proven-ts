import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function registered(key: object): PositiveOrZeroNumber {
  const registry = new FinalizationRegistry<number>((_held: number): void => {});
  registry.register(key, 1);
  return registry.unregister(key) ? -1 : 1;
}
