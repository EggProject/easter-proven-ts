import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
function Price(properties: { readonly price: PositiveOrZeroNumber }): JSX.Element {
  return <span>{properties.price}</span>;
}
export function page(): JSX.Element {
  return <Price price={-1} />;
}
