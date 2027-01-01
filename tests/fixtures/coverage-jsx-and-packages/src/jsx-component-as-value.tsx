import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { ComponentType, JSX } from "react";
interface PriceProperties {
  readonly price: PositiveOrZeroNumber;
}
export function page(Price: ComponentType<PriceProperties>): JSX.Element {
  return <Price price={1} />;
}
export function pageWrong(Price: ComponentType<PriceProperties>): JSX.Element {
  return <Price price={-1} />;
}
