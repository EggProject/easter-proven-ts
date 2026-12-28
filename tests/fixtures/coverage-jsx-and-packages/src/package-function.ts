import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { createElement } from "react";
export function element(): PositiveOrZeroNumber {
  return createElement("span", null, "text").type.length;
}
export function elementWrong(): PositiveOrZeroNumber {
  return createElement("span", null, "text").type.length - 5;
}
