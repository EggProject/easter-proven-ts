// The check of a type that contains itself asks about each part once.
interface First {
  readonly next: Between;
  readonly tag: "first";
}
interface Between {
  readonly back: First;
}
interface Second {
  readonly next: Between;
  readonly tag: "second";
}
export function tagOf(value: First | Second): string {
  return value.tag;
}

interface Tree {
  readonly price: number;
  readonly children: readonly Tree[];
  readonly named: ReadonlyMap<string, Tree>;
}
export function priceOf(tree: Tree): number {
  return tree.price;
}

type Nested = string | readonly Nested[];
export function kindOf(value: Nested): string {
  return typeof value;
}

export default { tagOf, priceOf, kindOf };
