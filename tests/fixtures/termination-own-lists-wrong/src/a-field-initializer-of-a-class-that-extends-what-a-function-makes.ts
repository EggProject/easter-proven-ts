// A field initializer of a class that extends what a function makes.
const kept: number[] = [1];
function make(): new () => object {
  return class {
    public constructor() {
      kept.push(1);
    }
  };
}
class Line extends make() {}
function read(all: readonly number[]): void {
  const lines: object[] = [];
  for (let index = 0; index < all.length; index++) {
    lines.push(new Line());
  }
}
export function f(): void {
  read(kept);
}
