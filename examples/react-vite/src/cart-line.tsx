import type { ChangeEvent, ReactElement } from "react";
import type {
  NonEmptyString,
  PositiveInteger,
  PositiveOrZeroNumber,
} from "@easter-proven-ts/types";
import { lineLabel, lineTotal, roundCents } from "./cart";
import { useCallback } from "react";

// An element is a call of its component, so each attribute of <CartLine> is proven against these types. With a plain number here, the component would have to parse the price before it calls the cart.
interface LineProperties {
  readonly name: NonEmptyString;
  readonly price: PositiveOrZeroNumber;
  readonly quantity: PositiveInteger;
  readonly onQuantity: (quantity: number) => void;
}

/**
 * One line of the cart with an input for its quantity.
 * @param properties - The line and the handler of a new quantity.
 * @returns The line.
 */
const CartLine = (properties: LineProperties): ReactElement => {
  const { name, price, quantity, onQuantity } = properties;
  // A bad value (0, 1.5, empty) is rejected by parseQuantity in updateQuantity.
  const changeQuantity = useCallback(
    (event: ChangeEvent<HTMLInputElement>): void => {
      onQuantity(Number(event.target.value));
    },
    [onQuantity],
  );
  const total = roundCents(lineTotal(price, quantity));

  return (
    <li>
      {lineLabel(name, quantity)}
      {": "}
      {total}
      <input type="number" value={quantity} onChange={changeQuantity} />
    </li>
  );
};

export { CartLine };
