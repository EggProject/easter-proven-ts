import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
function List(properties: { readonly children: PositiveOrZeroNumber }): JSX.Element {
  return <span>{properties.children}</span>;
}
export function page(): JSX.Element {
  return <List>{-1}</List>;
}
