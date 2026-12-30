import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
interface PriceProperties {
  readonly price: PositiveOrZeroNumber;
}
export function page(Price: (properties: PriceProperties) => JSX.Element): JSX.Element {
  return <Price price={-1} />;
}
