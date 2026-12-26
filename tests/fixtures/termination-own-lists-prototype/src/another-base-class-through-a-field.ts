// Another base class through a field.
const kept: number[] = [1];
class Item {}
class Loud {
  public constructor() {
    kept.push(1);
  }
}
class Line extends Item {}
(Line as unknown as { __proto__: unknown }).__proto__ = Loud;
function read(all: readonly number[]): void {
  const lines: Line[] = [];
  for (const one of all) {
    lines.push(new Line());
  }
}
export function f(): void {
  read(kept);
}
