// A loop reads a parameter that cannot be of the decorated class.
function noted(method: () => number, _context: ClassMethodDecoratorContext): () => number {
  return method;
}
class Clock {
  @noted public now(): number {
    return 1;
  }
}
interface Box {
  readonly count: number;
}
export function f(values: number[], box: Box): number {
  let sum = 0;
  for (const value of values) {
    sum = sum + value * box.count;
  }
  return sum;
}
export function g(): number {
  return new Clock().now();
}
