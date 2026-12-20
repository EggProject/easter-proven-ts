import { Component, signal } from "@angular/core";
import type { NonEmptyString, NonNegative, PositiveInt } from "@ts-contracts/types";

import { lineLabel, lineTotal, roundCents } from "../../cart/dist/cart.js";

@Component({
  selector: "app-root",
  template: `
    <h1>Cart</h1>
    <p>{{ label() }}: {{ total() }}</p>
    <input type="number" [value]="qty()" (input)="setQty($any($event.target).valueAsNumber)" />
    <p role="alert">{{ error() }}</p>
  `,
})
export class AppComponent {
  readonly price: NonNegative = 4.5;
  readonly qty = signal<PositiveInt>(2);
  readonly error = signal("");

  label(): NonEmptyString {
    return lineLabel("Green tea", this.qty());
  }

  total(): NonNegative {
    return roundCents(lineTotal(this.price, this.qty()));
  }

  setQty(value: PositiveInt): void {
    try {
      lineTotal(this.price, value);
      this.qty.set(value);
      this.error.set("");
    } catch (e) {
      this.error.set(e instanceof Error ? e.message : "invalid quantity");
    }
  }
}
