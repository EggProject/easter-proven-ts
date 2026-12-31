// The types of written-types.ts, with variables whose type TypeScript works out from the value.
import { type Holding, type Labelled, type Listed, Meter, type OnlySetter, type Prices, Registry, Sealed } from "./written-types";

function makePrices(): Prices {
  return {};
}
interface View {
  price: number;
}
function makeView(): View {
  return { price: 1 };
}
function makeMap(): Map<string, number> {
  return new Map<string, number>();
}
function makeSet(): Set<number> {
  return new Set<number>();
}
export function indexed(): Prices {
  const own = makePrices();
  setTimeout((): void => {
    own["a"] = -1;
  }, 0);
  return own;
}
export function setter(): Meter {
  const own = new Meter();
  setTimeout((): void => {
    own.price = -1;
  }, 0);
  return own;
}
export function privateField(): Sealed {
  const own = new Sealed();
  setTimeout((): void => {
    Sealed.change(own);
  }, 0);
  return own;
}
export function onlySetter(make: () => OnlySetter): OnlySetter {
  const own = make();
  setTimeout((): void => {
    own.price = -1;
  }, 0);
  return own;
}
export function extendedInterface(make: () => Labelled): Labelled {
  const own = make();
  setTimeout((): void => {
    own.set("a", -1);
  }, 0);
  return own;
}
export function extendedClass(): Registry {
  const own = new Registry();
  setTimeout((): void => {
    own.set("a", -1);
  }, 0);
  return own;
}
export function extendedArray(make: () => Listed): Listed {
  const own = make();
  setTimeout((): void => {
    own.push(-1);
  }, 0);
  return own;
}
export function partOfAnIntersection(make: () => Holding): Holding {
  const own = make();
  setTimeout((): void => {
    own.both.set("a", -1);
  }, 0);
  return own;
}
export function plain(): View {
  const own = makeView();
  setTimeout((): void => {
    own.price = -1;
  }, 0);
  return own;
}
export function map(): Map<string, number> {
  const own = makeMap();
  setTimeout((): void => {
    own.set("a", -1);
  }, 0);
  return own;
}
export function set(): Set<number> {
  const own = makeSet();
  setTimeout((): void => {
    own.add(-1);
  }, 0);
  return own;
}

const sharedView = makeView();
export function shared(): View {
  return sharedView;
}
