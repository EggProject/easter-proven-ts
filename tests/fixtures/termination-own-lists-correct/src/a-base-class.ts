// A base class.
class Item {
  readonly #name: string;
  public constructor(name: string) {
    this.#name = name;
  }
  public name(): string {
    return this.#name;
  }
}
class Line extends Item {
  public readonly tags: string[] = [];
  public constructor(public readonly price: number) {
    super("a");
  }
}
export function f(all: readonly number[]): Line[] {
  const found: Line[] = [];
  for (const price of all) {
    found.push(new Line(price));
  }
  return found;
}
