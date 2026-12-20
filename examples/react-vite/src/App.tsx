import { useState } from "react";
import type { ChangeEvent, JSX } from "react";
import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@ts-contracts/types";

import { applyDiscount, lineLabel, lineTotal, parseName, parsePrice, parseQuantity, percentOff, roundCents } from "./cart";

// Properties of a component are an object: their fields are not tracked by
// the prover, so the component parses them before calling the cart.
interface LineProperties {
  name: string;
  price: number;
  quantity: number;
  onQuantity: (quantity: number) => void;
}

function CartLine(properties: LineProperties): JSX.Element {
  return (
    <li>
      {lineLabel(parseName(properties.name), parseQuantity(properties.quantity))}: {roundCents(lineTotal(parsePrice(properties.price), parseQuantity(properties.quantity)))}
      <input
        type="number"
        value={properties.quantity}
        // A bad value (0, 1.5, empty) is rejected by parseQuantity in updateQuantity.
        onChange={(event: ChangeEvent<HTMLInputElement>): void => properties.onQuantity(Number(event.target.value))}
      />
    </li>
  );
}

export function App(): JSX.Element {
  const [teaQuantity, setTeaQuantity] = useState<PositiveInt>(2);
  const [error, setError] = useState<NonEmptyString | null>(null);
  const discount: NonNegative = 1;
  const vipRate: Percent = 10;

  const updateQuantity = (quantity: number): void => {
    try {
      const checked = parseQuantity(quantity);
      setTeaQuantity(checked);
      setError(null);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "invalid quantity");
    }
  };

  const subtotal = lineTotal(4.5, parseQuantity(teaQuantity));
  const total = roundCents(percentOff(applyDiscount(subtotal, discount), vipRate));

  return (
    <main>
      <h1>Cart</h1>
      <ul>
        <CartLine name="Green tea" price={4.5} quantity={teaQuantity} onQuantity={updateQuantity} />
      </ul>
      <p>Total: {total}</p>
      {error === null ? null : <p role="alert">{error}</p>}
    </main>
  );
}
