// Another base class for an index.
const kept: number[] = [1];
class Item {}
class Loud {
  public constructor() {
    kept.push(1);
  }
}
class Line extends Item {
  public constructor() {
    super();
  }
}
Reflect.setPrototypeOf(Line, Loud);
function read(all: readonly number[]): void {
  const lines: Line[] = [];
  for (let index = 0; index < all.length; index++) {
    lines.push(new Line());
  }
}
export function f(): void {
  read(kept);
}
