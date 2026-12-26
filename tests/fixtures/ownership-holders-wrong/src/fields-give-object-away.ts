import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Plain {
  price: number;
}
const saved: Plain[] = [];
function keep(given: Plain): number {
  saved.push(given);
  return saved.length;
}
class Given {
  price: PositiveOrZeroNumber = 5;
  readonly place: number = keep(this);
}
class Pushed {
  price: PositiveOrZeroNumber = 5;
  readonly place: number = saved.push(this);
}
class Named {
  price: PositiveOrZeroNumber = 5;
  readonly plain: Plain = this;
}
class Tied {
  price: PositiveOrZeroNumber = 5;
  plain: Plain | undefined = undefined;
  tie(): void {
    this.plain = this;
  }
}
export function tied(): Tied {
  const made = new Tied();
  made.tie();
  return made;
}
export function objects(): number {
  return new Given().place + new Pushed().place + new Named().plain.price;
}
