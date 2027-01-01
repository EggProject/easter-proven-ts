// Loops take objects apart that cannot be the Proxy of the module.
interface Box {
  readonly count: number;
}
const shadow: Box = new Proxy({ count: 1 }, { get: (): number => 2 });
export function f(boxes: readonly Box[]): number[] {
  const made: number[] = [];
  for (const { count } of boxes) {
    made.push(count);
  }
  return made;
}
export function g(): number {
  return shadow.count;
}
