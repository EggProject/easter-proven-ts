// Another base class for a traversal.
const kept: number[] = [1];
class Item {}
class Loud {
  public constructor() {
    kept.push(1);
  }
}
class Line extends Item {}
Object.setPrototypeOf(Line, Loud);
function read(all: readonly number[]): void {
  const lines: Line[] = [];
  for (const one of all) {
    lines.push(new Line());
  }
}
export function f(): void {
  read(kept);
}
