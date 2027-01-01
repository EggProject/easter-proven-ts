import type {
  NonEmptyString,
  PositiveInteger,
  PositiveOrZeroNumber,
} from "@easter-proven-ts/types";
import type { JSX } from "react";
import { lineLabel } from "@/lib/cart";

// An element is a call of its component, so each attribute of <CartLine> is proven against these types.
interface LineProperties {
  readonly name: NonEmptyString;
  readonly quantity: PositiveInteger;
  readonly total: PositiveOrZeroNumber;
}

/**
 * One line of the cart.
 * @param properties - The product, how many of it, and the price of the line.
 * @returns The line.
 */
const CartLine = (properties: LineProperties): JSX.Element => {
  const { name, quantity, total } = properties;
  return (
    <p>
      {lineLabel(name, quantity)}
      {": "}
      {total}
    </p>
  );
};

export { CartLine };
