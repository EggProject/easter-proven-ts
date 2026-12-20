import { lineTotal, parsePrice, parseQuantity, roundCents } from "./cart";

const price = document.querySelector<HTMLInputElement>("#price");
const quantity = document.querySelector<HTMLInputElement>("#quantity");
const output = document.querySelector<HTMLOutputElement>("#total");

/** Shows the line total, or why the input is rejected. */
function render(rawPrice: string, rawQuantity: string): void {
  if (!output) {
    return;
  }
  try {
    output.textContent = String(roundCents(lineTotal(parsePrice(Number(rawPrice)), parseQuantity(Number(rawQuantity)))));
  } catch (error) {
    output.textContent = error instanceof Error ? error.message : "invalid input";
  }
}

const update = (): void => {
  render(price?.value ?? "", quantity?.value ?? "");
};
price?.addEventListener("input", update);
quantity?.addEventListener("input", update);
update();
