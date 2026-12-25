import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Item {
  readonly name: string;
  readonly tags: readonly string[];
  readonly inner?: Item;
}
export function guarded(item: Item | undefined): PositiveOrZeroNumber {
  if (item === undefined) {
    return 1;
  }
  const parts: string[] | undefined = item?.name.split(",");
  return parts === undefined ? -1 : 1;
}
export function neverStops(item: Item): PositiveOrZeroNumber {
  const parts: string[] | undefined = item?.name.split(",");
  return parts === undefined ? -1 : 1;
}
export function splitWrong(item: Item | undefined): PositiveOrZeroNumber {
  const parts = item?.name.split(",");
  return parts === undefined ? -1 : 1;
}
export function mapWrong(item: Item | undefined): PositiveOrZeroNumber {
  const tags = item?.tags.map((tag: string): string => tag);
  return tags === undefined ? -1 : 1;
}
export function fieldWrong(item: Item): PositiveOrZeroNumber {
  return item.inner?.name.split(",") === undefined ? -1 : 1;
}
export function elementWrong(items: readonly Item[]): PositiveOrZeroNumber {
  return items[0]?.name!.split(",") === undefined ? -1 : 1;
}
export function textWrong(text: string | undefined): PositiveOrZeroNumber {
  return text?.split(",") === undefined ? -1 : 1;
}
export function rowWrong(rows: readonly (readonly number[])[]): PositiveOrZeroNumber {
  return rows[0]?.[5] === undefined ? -1 : 1;
}
export function brokenChain(item: Item | undefined): PositiveOrZeroNumber {
  const name = (item?.name)!.split(",");
  return name.length < 0 ? -1 : 1;
}
