import type { Percent, PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";
import {
  addItem,
  applyDiscount,
  emptyCart,
  firstLineTotal,
  parseItem,
  parseQuantity,
  percentOff,
  roundCents,
} from "./cart";
import { useCallback, useState } from "react";
import { CartLine } from "./cart-line";
import type { JSX } from "react";

/**
 * The cart: one line whose quantity the user can change, and the total.
 * @returns The cart.
 */
const Application = (): JSX.Element => {
  const initialQuantity: PositiveInteger = 2;
  const teaPrice: PositiveOrZeroNumber = 4.5;
  const discount: PositiveOrZeroNumber = 1;
  const vipRate: Percent = 10;
  // The JavaScript of React keeps the state, and the proof does not follow it there: what comes out is parsed again.
  const [storedQuantity, setStoredQuantity] = useState<PositiveInteger>(initialQuantity);
  const [problem, setProblem] = useState("");

  const updateQuantity = useCallback((quantity: number): void => {
    try {
      setStoredQuantity(parseQuantity(quantity));
      setProblem("");
    } catch (error) {
      setProblem(error instanceof RangeError ? error.message : "invalid quantity");
    }
  }, []);

  const subtotal = firstLineTotal(
    addItem(emptyCart(), parseItem("Green tea", teaPrice, storedQuantity)),
  );
  const total = roundCents(percentOff(applyDiscount(subtotal, discount), vipRate));

  return (
    <main>
      <h1>{"Cart"}</h1>
      <ul>
        <CartLine
          name="Green tea"
          price={teaPrice}
          quantity={parseQuantity(storedQuantity)}
          onQuantity={updateQuantity}
        />
      </ul>
      <p>
        {"Total: "}
        {total}
      </p>
      <p role="alert">{problem}</p>
    </main>
  );
};

export { Application };
