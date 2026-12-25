import type { Price } from "./lowest";
import type { Currency } from "./currency";

export function valueOf(price: Price, currency: Currency): number {
  return currency === "EUR" ? price.value : 0;
}
