// Nobody can write any of these types, so each value may have many holders, whether the variable
// writes its type or not.
export interface View {
  readonly price: number;
}
export interface Prices {
  readonly [name: string]: number;
}
export class Meter {
  readonly #price: number = 1;
  get price(): number {
    return this.#price;
  }
}
export interface Nested {
  readonly view: View;
  readonly views: readonly View[];
}
export interface Linked {
  readonly price: number;
  readonly next: Linked | undefined;
}
export interface Listed extends ReadonlyArray<number> {
  readonly label: string;
}
export class OrderError extends Error {
  readonly order: string = "a";
}
export class Failure extends Error {}

function makeView(): View {
  return { price: 1 };
}
const inferred = makeView();
const declared: View = makeView();
export function fromInferred(): View {
  return inferred;
}
export function fromDeclared(): View {
  return declared;
}

export function capturedView(): View {
  const own = makeView();
  setTimeout((): void => {
    console.log(own.price);
  }, 0);
  return own;
}
export function writtenPrices(make: () => Prices): Prices {
  const own: Prices = make();
  setTimeout((): void => {
    console.log(own["a"]);
  }, 0);
  return own;
}
export function inferredPrices(make: () => Prices): Prices {
  const own = make();
  setTimeout((): void => {
    console.log(own["a"]);
  }, 0);
  return own;
}
export function writtenMeter(): Meter {
  const own: Meter = new Meter();
  setTimeout((): void => {
    console.log(own.price);
  }, 0);
  return own;
}
export function inferredMeter(): Meter {
  const own = new Meter();
  setTimeout((): void => {
    console.log(own.price);
  }, 0);
  return own;
}
export function writtenNested(make: () => Nested): Nested {
  const own: Nested = make();
  setTimeout((): void => {
    console.log(own.view.price);
  }, 0);
  return own;
}
export function inferredNested(make: () => Nested): Nested {
  const own = make();
  setTimeout((): void => {
    console.log(own.view.price);
  }, 0);
  return own;
}
export function writtenLinked(make: () => Linked): Linked {
  const own: Linked = make();
  setTimeout((): void => {
    console.log(own.next?.price);
  }, 0);
  return own;
}
export function inferredLinked(make: () => Linked): Linked {
  const own = make();
  setTimeout((): void => {
    console.log(own.next?.price);
  }, 0);
  return own;
}
export function writtenListed(make: () => Listed): Listed {
  const own: Listed = make();
  setTimeout((): void => {
    console.log(own[0]);
  }, 0);
  return own;
}
export function inferredListed(make: () => Listed): Listed {
  const own = make();
  setTimeout((): void => {
    console.log(own[0]);
  }, 0);
  return own;
}
export function writtenError(): OrderError {
  const own: OrderError = new OrderError("a");
  setTimeout((): void => {
    console.log(own.order);
  }, 0);
  return own;
}
export function inferredError(): OrderError {
  const own = new OrderError("a");
  setTimeout((): void => {
    console.log(own.order);
  }, 0);
  return own;
}
export function writtenEmptyError(): Failure {
  const own: Failure = new Failure("a");
  setTimeout((): void => {
    console.log(own.message);
  }, 0);
  return own;
}
export function inferredEmptyError(): Failure {
  const own = new Failure("a");
  setTimeout((): void => {
    console.log(own.message);
  }, 0);
  return own;
}
