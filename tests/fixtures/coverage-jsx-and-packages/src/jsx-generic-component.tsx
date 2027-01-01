import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
interface ListProperties<Item> {
  readonly item: Item;
  readonly check: (item: Item) => number;
}
function List<Item>(properties: ListProperties<Item>): JSX.Element {
  return <span>{properties.check(properties.item)}</span>;
}
function need(price: PositiveOrZeroNumber): number {
  return price;
}
export function page(): JSX.Element {
  return <List<PositiveOrZeroNumber> item={1} check={need} />;
}
export function pageWrong(): JSX.Element {
  return <List<PositiveOrZeroNumber> item={-1} check={need} />;
}
