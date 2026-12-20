import { useState } from "react";
import type { ChangeEvent, JSX } from "react";
import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@ts-contracts/types";

import { applyDiscount, lineLabel, lineTotal, parseName, parsePrice, parseQuantity, percentOff, roundCents } from "./cart";

// Properties of a component are an object: their fields are not tracked by
// the prover, so the component parses them before calling the cart.
interface LineProps {
  name: string;
  price: number;
  qty: number;
  onQty: (qty: number) => void;
}

function CartLine(props: LineProps): JSX.Element {
  return (
    <li>
      {lineLabel(parseName(props.name), parseQuantity(props.qty))}: {roundCents(lineTotal(parsePrice(props.price), parseQuantity(props.qty)))}
      <input
        type="number"
        value={props.qty}
        // A bad value (0, 1.5, empty) is rejected by parseQuantity in updateQty.
        onChange={(event: ChangeEvent<HTMLInputElement>): void => props.onQty(Number(event.target.value))}
      />
    </li>
  );
}

export function App(): JSX.Element {
  const [teaQty, setTeaQty] = useState<PositiveInt>(2);
  const [error, setError] = useState<NonEmptyString | null>(null);
  const discount: NonNegative = 1;
  const vipRate: Percent = 10;

  const updateQty = (qty: number): void => {
    try {
      const checked = parseQuantity(qty);
      setTeaQty(checked);
      setError(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : "invalid quantity");
    }
  };

  const subtotal = lineTotal(4.5, parseQuantity(teaQty));
  const total = roundCents(percentOff(applyDiscount(subtotal, discount), vipRate));

  return (
    <main>
      <h1>Cart</h1>
      <ul>
        <CartLine name="Green tea" price={4.5} qty={teaQty} onQty={updateQty} />
      </ul>
      <p>Total: {total}</p>
      {error === null ? null : <p role="alert">{error}</p>}
    </main>
  );
}
