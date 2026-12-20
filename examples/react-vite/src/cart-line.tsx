import type { ChangeEvent, ReactElement } from "react";
import { lineLabel, lineTotal, parseName, parsePrice, parseQuantity, roundCents } from "./cart";
import { useCallback } from "react";

// Properties of a component are an object: their fields are not tracked by the prover, so the component parses them before calling the cart.
interface LineProperties {
  readonly name: string;
  readonly price: number;
  readonly quantity: number;
  readonly onQuantity: (quantity: number) => void;
}

/**
 * One line of the cart with an input for its quantity.
 * @param {LineProperties} properties - The line and the handler of a new quantity.
 * @returns {ReactElement} The line.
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
  const checkedQuantity = parseQuantity(quantity);
  const total = roundCents(lineTotal(parsePrice(price), checkedQuantity));

  return (
    <li>
      {lineLabel(parseName(name), checkedQuantity)}
      {": "}
      {total}
      <input type="number" value={quantity} onChange={changeQuantity} />
    </li>
  );
};

export { CartLine };
