import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
}

export function unknownStartWrong(items: ReadonlyMap<string, Item>): PositiveOrZeroNumber {
  return items.get("tea")?.name.split(",") === undefined ? -1 : 1;
}
