import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
function Price(properties: { readonly price: PositiveOrZeroNumber }): JSX.Element {
  return <span>{properties.price}</span>;
}
export function priceOf(): PositiveOrZeroNumber {
  const element: JSX.Element = <Price price={1} />;
  return element.props.price;
}
