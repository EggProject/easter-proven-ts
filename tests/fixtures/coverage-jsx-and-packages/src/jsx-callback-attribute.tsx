import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
function Price(properties: { readonly read: () => PositiveOrZeroNumber }): JSX.Element {
  return <span>{properties.read()}</span>;
}
export function page(): JSX.Element {
  return <Price read={(): PositiveOrZeroNumber => 1} />;
}
export function pageWrong(): JSX.Element {
  return <Price read={(): number => -1} />;
}
