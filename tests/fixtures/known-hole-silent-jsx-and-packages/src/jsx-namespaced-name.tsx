import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

import type { JSX } from "react";
declare module "react" {
  namespace JSX {
    interface IntrinsicElements {
      "price:tag": { readonly "price:amount": PositiveOrZeroNumber };
    }
  }
}
export function page(): JSX.Element {
  return <price:tag price:amount={-1} />;
}
