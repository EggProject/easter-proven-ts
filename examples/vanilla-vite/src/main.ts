import { lineTotal, parsePrice, parseQuantity, roundCents } from "./cart";

const price = document.querySelector<HTMLInputElement>("#price");
const quantity = document.querySelector<HTMLInputElement>("#quantity");
const output = document.querySelector<HTMLOutputElement>("#total");

/**
 * The line total of the input, rounded to cents.
 * @param {string} priceText - The text of the price field.
 * @param {string} quantityText - The text of the quantity field.
 * @returns {string} The total, as text.
 */
const totalText = (priceText: string, quantityText: string): string => {
  const line = lineTotal(parsePrice(Number(priceText)), parseQuantity(Number(quantityText)));
  return String(roundCents(line));
};

/**
 * The line total, or why the input is rejected.
 * @param {string} priceText - The text of the price field.
 * @param {string} quantityText - The text of the quantity field.
 * @returns {string} The text to show.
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
