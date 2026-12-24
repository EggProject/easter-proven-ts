import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const registry = new FinalizationRegistry<PositiveOrZeroNumber>((_held: number): void => {});
export function registered(key: object): void {
  registry.register(key, -1);
}
