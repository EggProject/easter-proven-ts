import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
function Price(properties: { readonly price: PositiveOrZeroNumber }): JSX.Element {
  return <span>{properties.price}</span>;
}
export function page(): JSX.Element {
  const properties = { price: -1 } as const;
  return <Price {...properties} price={1} />;
}
export function pageWrong(): JSX.Element {
  const properties = { price: -1 } as const;
  return <Price {...properties} />;
}
