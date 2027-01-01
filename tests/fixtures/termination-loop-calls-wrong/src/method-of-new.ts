class Line {
  constructor(readonly all: number[]) {}
  text(): number {
    return this.all.push(1);
  }
}
export function methodOfNew(items: number[]): number {
  let n = 0;
  for (const item of items) {
    void new Line(items).text();
  }
  return n;
}
export const probe = (): number => methodOfNew([1]);
