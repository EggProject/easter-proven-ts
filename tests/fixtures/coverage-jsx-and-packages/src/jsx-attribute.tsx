import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
let kept: PositiveOrZeroNumber = 1;
function Price(properties: { readonly price: PositiveOrZeroNumber }): JSX.Element {
  kept = properties.price;
  return <span>{kept}</span>;
}
export function page(): JSX.Element {
  return <Price price={1} />;
}
export function pageWrong(): JSX.Element {
  return <Price price={-1} />;
}
