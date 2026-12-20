import { addItem, emptyCart, firstLineTotal, parseItem, roundCents } from "./cart";

const price = document.querySelector<HTMLInputElement>("#price");
const quantity = document.querySelector<HTMLInputElement>("#quantity");
const output = document.querySelector<HTMLOutputElement>("#total");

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
 * Shows the result of the current input.
 */
const update = (): void => {
  if (output !== null) {
    output.textContent = resultText(price?.value ?? "", quantity?.value ?? "");
  }
};

price?.addEventListener("input", update);
quantity?.addEventListener("input", update);
update();
