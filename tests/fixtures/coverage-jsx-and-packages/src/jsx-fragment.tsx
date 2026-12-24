import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
function need(price: PositiveOrZeroNumber): number {
  return price;
}
export function page(): JSX.Element {
  return <>text {need(1)}</>;
}
export function pageWrong(): JSX.Element {
  return <>text {need(-1)}</>;
}
