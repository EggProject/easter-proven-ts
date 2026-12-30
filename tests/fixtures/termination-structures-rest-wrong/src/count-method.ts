interface Shape { area(): number }
export function f(shapes: readonly Shape[]): number { let last = 0; for (const shape of shapes) { last = shape.area(); } return last; }
