import { useState } from "react";
import type { ChangeEvent, JSX } from "react";
import type { NonEmptyString, NonNegative, Percent, PositiveInt } from "@ts-contracts/types";

import { applyDiscount, lineLabel, lineTotal, percentOff, roundCents } from "./cart";

interface LineProps {
  name: NonEmptyString;
  price: NonNegative;
  qty: PositiveInt;
  onQty: (qty: PositiveInt) => void;
}

function CartLine(props: LineProps): JSX.Element {
  return (
    <li>
      {lineLabel(props.name, props.qty)}: {roundCents(lineTotal(props.price, props.qty))}
      <input
        type="number"
        value={props.qty}
        // A bad value (0, 1.5, empty) is rejected at runtime by the entry
        // check of the cart function that receives it.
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

  const updateQty = (qty: PositiveInt): void => {
    try {
      lineTotal(4.5, qty);
      setTeaQty(qty);
      setError(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : "invalid quantity");
    }
  };

  const subtotal = lineTotal(4.5, teaQty);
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
