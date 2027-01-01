import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { createContext } from "react";
import type { JSX } from "react";
export const PriceContext = createContext<PositiveOrZeroNumber>(0);
export function Page(): JSX.Element {
  return <PriceContext value={1}>text</PriceContext>;
}
export function PageWrong(): JSX.Element {
  return <PriceContext value={-1}>text</PriceContext>;
}
export function ProviderWrong(): JSX.Element {
  return <PriceContext.Provider value={-1}>text</PriceContext.Provider>;
}
