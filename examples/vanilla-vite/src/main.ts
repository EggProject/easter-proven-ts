import type { NonNegative, PositiveInt } from "@ts-contracts/types";

import { lineTotal, roundCents } from "./cart";

const price = document.querySelector<HTMLInputElement>("#price");
const qty = document.querySelector<HTMLInputElement>("#qty");
const output = document.querySelector<HTMLOutputElement>("#total");

/** Shows the line total, or the contract violation for bad input. */
function render(priceValue: NonNegative, qtyValue: PositiveInt): void {
  if (!output) {
    return;
  }
  try {
    output.textContent = String(roundCents(lineTotal(priceValue, qtyValue)));
  } catch (error) {
    output.textContent = error instanceof Error ? error.message : "invalid input";
  }
}

const update = (): void => render(Number(price?.value), Number(qty?.value));
price?.addEventListener("input", update);
qty?.addEventListener("input", update);
update();
