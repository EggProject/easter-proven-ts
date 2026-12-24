import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import { createContext, useContext } from "react";
import type { JSX } from "react";
const PriceContext = createContext<PositiveOrZeroNumber>(1);
export function Price(): JSX.Element {
  const price: PositiveOrZeroNumber = useContext(PriceContext);
  return <span>{price}</span>;
}
export function Page(): JSX.Element {
  return (
    <PriceContext value={1}>
      <Price />
    </PriceContext>
  );
}
