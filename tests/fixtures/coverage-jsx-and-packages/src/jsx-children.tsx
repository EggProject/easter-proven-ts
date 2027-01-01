import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
function List(properties: { readonly children: PositiveOrZeroNumber }): JSX.Element {
  return <span>{properties.children}</span>;
}
function Table(properties: { readonly children: readonly PositiveOrZeroNumber[] }): JSX.Element {
  return <span>{properties.children[0]}</span>;
}
export function page(): JSX.Element {
  return (
    <div>
      <List>{1}</List>
      <Table>
        {1}
        {2}
      </Table>
    </div>
  );
}
export function pageWrong(): JSX.Element {
  return <List>{-1}</List>;
}
export function tableWrong(): JSX.Element {
  return (
    <Table>
      {1}
      {-1}
    </Table>
  );
}
