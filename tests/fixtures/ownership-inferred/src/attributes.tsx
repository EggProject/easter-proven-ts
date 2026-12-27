import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import type { JSX } from "react";

type Item = { price: PositiveOrZeroNumber };

const sharedItem: Item = { price: 1 };

function Price(properties: { readonly item: Item }): JSX.Element {
  return <span>{properties.item.price}</span>;
}

export function List(properties: { readonly items: readonly Item[] }): JSX.Element {
  return (
    <ul>
      {properties.items.map(
        (item: Item): JSX.Element => (
          <Price item={item} />
        ),
      )}
    </ul>
  );
}

export function usedAfterElement(item: Item): JSX.Element {
  const element = <Price item={item} />;
  item.price = 0;
  return element;
}

export function sharedInAnElement(): JSX.Element {
  return <Price item={sharedItem} />;
}
