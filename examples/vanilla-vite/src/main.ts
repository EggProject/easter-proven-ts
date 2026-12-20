import { addItem, emptyCart, firstLineTotal, parseItem, roundCents } from "./cart";

/**
 * The line total of the input, rounded to cents.
 * @param priceText - The text of the price field.
 * @param quantityText - The text of the quantity field.
 * @returns The total, as text.
 */
const totalText = (priceText: string, quantityText: string): string => {
  const cart = addItem(emptyCart(), parseItem("line", Number(priceText), Number(quantityText)));
  return String(roundCents(firstLineTotal(cart)));
};

/**
 * The line total, or why the input is rejected.
 * @param priceText - The text of the price field.
 * @param quantityText - The text of the quantity field.
 * @returns The text to show.
 */
const resultText = (priceText: string, quantityText: string): string => {
  try {
    return totalText(priceText, quantityText);
  } catch (error) {
    return error instanceof RangeError ? error.message : "invalid input";
  }
};

/**
 * Shows the result of the current input. It looks the elements up on every run: a listener that captured them would be a second holder of the elements the module registers it on.
 */
const update = (): void => {
  const price = document.querySelector<HTMLInputElement>("#price");
  const quantity = document.querySelector<HTMLInputElement>("#quantity");
  const output = document.querySelector<HTMLOutputElement>("#total");
  if (output !== null) {
    output.textContent = resultText(price?.value ?? "", quantity?.value ?? "");
  }
};

document.querySelector<HTMLInputElement>("#price")?.addEventListener("input", update);
document.querySelector<HTMLInputElement>("#quantity")?.addEventListener("input", update);
update();
