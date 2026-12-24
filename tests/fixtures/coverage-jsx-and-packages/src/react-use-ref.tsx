import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { useRef } from "react";
import type { JSX, RefObject } from "react";
export function Price(properties: { readonly price: PositiveOrZeroNumber }): JSX.Element {
  const last: RefObject<PositiveOrZeroNumber> = useRef<PositiveOrZeroNumber>(properties.price);
  last.current = properties.price;
  return <span>{last.current}</span>;
}
export function PriceWrong(properties: { readonly price: PositiveOrZeroNumber }): JSX.Element {
  const last: RefObject<PositiveOrZeroNumber> = useRef<PositiveOrZeroNumber>(properties.price);
  last.current = -1;
  return <span>{last.current}</span>;
}
