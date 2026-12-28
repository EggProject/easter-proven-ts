class Pattern {
  constructor(readonly all: string[]) {}
  [Symbol.replace](text: string, by: string): string {
    this.all.push(text);
    return by;
  }
}
export function replaceSymbol(items: string[], pattern: Pattern): number {
  let n = 0;
  for (const item of items) {
    void item.replace(pattern, "b").length;
  }
  return n;
}
export const probe = (): number => {
  const items = ["a"];
  return replaceSymbol(items, new Pattern(items));
};
