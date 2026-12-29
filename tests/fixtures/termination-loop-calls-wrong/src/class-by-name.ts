const all: number[] = [1];
class Kind {
  constructor() {
    all.push(1);
  }
}
export function make(kind: new () => object): object {
  return new kind();
}
export function classByName(items: number[]): number {
  let n = 0;
  for (const item of items) {
    make(Kind);
    void item;
  }
  return n;
}
export const probe = (): number => classByName(all);
