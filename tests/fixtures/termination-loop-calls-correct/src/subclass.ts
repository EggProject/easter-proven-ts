abstract class Shape {
  abstract area(): number;
}
class Square extends Shape {
  constructor(readonly side: number) {
    super();
  }
  area(): number {
    return this.side > 0 ? 1 : 0;
  }
}
export function subclass(shapes: readonly Shape[]): number {
  let last = 0;
  for (const shape of shapes) {
    last = shape.area();
  }
  return last;
}
export const probe = (): unknown => subclass([new Square(1)]);
