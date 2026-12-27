import type { PositiveInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

// Correct programs whose types are generic, mapped, conditional or looked up: each compiles, and each check at run time lets the values through.

interface Item {
  readonly name: string;
  readonly price: PositiveOrZeroNumber;
  readonly discount?: PositiveOrZeroNumber;
}

export function partial(): Partial<Item> {
  return { price: 1 };
}

export function emptyPartial(): Partial<Item> {
  return {};
}

export function required(): Required<Item> {
  return { name: "tea", price: 1, discount: 0 };
}

export function readonly(): Readonly<Item> {
  return { name: "tea", price: 1 };
}

export function picked(): Pick<Item, "price" | "discount"> {
  return { price: 1 };
}

export function omitted(): Omit<Item, "name" | "discount"> {
  return { price: 1 };
}

export function omittedFromAnIntersection(): Omit<Item & { readonly count: PositiveInteger }, "name"> {
  return { price: 1, count: 2 };
}

export function recorded(): Record<"milk" | "tea", Item> {
  return { milk: { name: "milk", price: 1 }, tea: { name: "tea", price: 2 } };
}

export function lookedUp(item: Item): Item["price"] {
  return item.price;
}

export function priceOfPartial(item: Partial<Item>): PositiveOrZeroNumber {
  return item.price === undefined ? 0 : item.price;
}

export function priceOfRequired(item: Required<Item>): PositiveOrZeroNumber {
  return item.discount;
}

type Elements<Value> = Value extends readonly (infer Part)[] ? Part : never;
export function element(): Elements<Item[]> {
  return { name: "tea", price: 1 };
}

interface Box<Value, Other = Value> {
  readonly value: Value;
  readonly other: Other;
}
export function boxed(): Box<PositiveOrZeroNumber> {
  return { value: 1, other: 2 };
}
export function boxedText(): Box<PositiveOrZeroNumber, string> {
  return { value: 1, other: "two" };
}
export function sumOfBox(box: Box<PositiveOrZeroNumber>): PositiveOrZeroNumber {
  return box.value;
}

interface Tree<Value> {
  readonly value: Value;
  readonly children: readonly Tree<Value>[];
}
export function tree(): Tree<PositiveOrZeroNumber> {
  return { value: 1, children: [{ value: 2, children: [] }] };
}

type DeepReadonly<Value> = Value extends object ? { readonly [Key in keyof Value]: DeepReadonly<Value[Key]> } : Value;
interface Basket {
  first: Item;
  prices: PositiveOrZeroNumber[];
}
export function deep(): DeepReadonly<Basket> {
  return { first: { name: "tea", price: 1 }, prices: [1, 2] };
}

function store(price: PositiveOrZeroNumber): Item {
  return { name: "tea", price };
}
export function stored(): ReturnType<typeof store> {
  return store(1);
}

interface Parent {
  readonly children: readonly Child[];
  readonly price: PositiveOrZeroNumber;
}
interface Child extends Parent {
  readonly age: PositiveInteger;
}
export function family(): Parent {
  return { price: 1, children: [{ price: 2, age: 3, children: [] }] };
}

interface Node {
  readonly price: PositiveOrZeroNumber;
  readonly next?: Partial<Node>;
}
export function linked(): Node {
  return { price: 1, next: { price: 2, next: {} } };
}

export function priceOf<Priced extends Item>(item: Priced): PositiveOrZeroNumber {
  return item.price;
}
export function used(): PositiveOrZeroNumber {
  return priceOf({ name: "tea", price: 1 });
}

export function anyValue(value: {}): string {
  return typeof value;
}

export function present(links: Partial<URL[]>): number {
  return links.length;
}
export function givenLinks(): number {
  return present([new URL("https://example.com"), undefined]);
}

interface Labelled {
  price: PositiveOrZeroNumber;
  name: string;
  label(): string;
}
export class Tea implements Labelled {
  price: PositiveOrZeroNumber = 1;
  name: string = "tea";
  label(): string {
    return this.name;
  }
}
export function nameOf({ price, ...rest }: Labelled): string {
  return price === 0 ? "free" : rest.name;
}
