import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { FunctionComponent, JSX } from "react";
interface PriceProperties {
  readonly price: PositiveOrZeroNumber;
}
export function page(Price: (properties: PriceProperties) => JSX.Element): JSX.Element {
  return <Price price={1} />;
}
export function pageOfReact(Price: FunctionComponent<PriceProperties>): JSX.Element {
  return <Price price={1} />;
}
export function pageWrong(Price: (properties: PriceProperties) => JSX.Element): JSX.Element {
  return <Price price={-1} />;
}
export function pageOfReactWrong(Price: FunctionComponent<PriceProperties>): JSX.Element {
  return <Price price={-1} />;
}
