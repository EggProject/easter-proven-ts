class Loud extends RegExp {
  readonly #all: string[];
  constructor(all: string[]) {
    super("a", "gu");
    this.#all = all;
  }
  override exec(text: string): RegExpExecArray | null {
    this.#all.push("a");
    return super.exec(text);
  }
}
export function matchesOfOwnPattern(items: string[], pattern: Loud): number {
  let last = 0;
  for (const item of items) {
    for (const found of item.matchAll(pattern)) {
      last = found.index;
    }
  }
  return last;
}
export const probe = (): unknown =>
  (() => {
    const all = ["a"];
    return matchesOfOwnPattern(all, new Loud(all));
  })();
