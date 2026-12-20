import type { JSX } from "react";

import { applyDiscount, lineLabel, lineTotal, roundCents } from "../lib/cart";

// A server component: the cart functions run on the server with their
// entry and exit checks.
export default function Page(): JSX.Element {
  const total = roundCents(applyDiscount(lineTotal(4.5, 3), 2));
  return (
    <main>
      <h1>Cart</h1>
      <p>
        {lineLabel("Green tea", 3)}: {total}
      </p>
      <p>
        API: <code>/api/total?price=4.5&amp;quantity=3&amp;discount=2</code>
      </p>
    </main>
  );
}
