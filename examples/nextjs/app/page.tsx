import { applyDiscount, lineLabel, lineTotal, roundCents } from "@/lib/cart";
import type { JSX } from "react";

/**
 * A server component: the cart functions run on the server with their entry and exit checks.
 * @returns {JSX.Element} The page.
 */
const Page = (): JSX.Element => {
  const teaPrice = 4.5;
  const teaQuantity = 3;
  const discount = 2;
  const total = roundCents(applyDiscount(lineTotal(teaPrice, teaQuantity), discount));
  return (
    <main>
      <h1>{"Cart"}</h1>
      <p>
        {lineLabel("Green tea", teaQuantity)}
        {": "}
        {total}
      </p>
      <p>
        {"API: "}
        <code>{"/api/total?price=4.5&quantity=3&discount=2"}</code>
      </p>
    </main>
  );
};

export default Page;
