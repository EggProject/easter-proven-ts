import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { Component } from "react";
import type { JSX } from "react";
class Price extends Component<{ readonly price: PositiveOrZeroNumber }> {
  override render(): JSX.Element {
    return <span>{this.props.price}</span>;
  }
}
export function page(): JSX.Element {
  return <Price price={1} />;
}
export function pageWrong(): JSX.Element {
  return <Price price={-1} />;
}
