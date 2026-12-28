class Line {
  constructor(readonly x: string) {}
  text(): string {
    return this.x;
  }
}
export function newMethod(items: readonly string[]): string {
  let last = "";
  for (const item of items) {
    last = new Line(item).text();
  }
  return last;
}
export const probe = (): unknown => newMethod(["a"]);
