// A loop copies a parameter that cannot be the Proxy of the module.
interface Box {
  count: number;
  readonly other: number;
}
const shadow: Box = new Proxy({ count: 1, other: 2 }, { get: (): number => 2 });
export function f(values: number[], box: Box): Box[] {
  const made: Box[] = [];
  for (const value of values) {
    made.push({ ...box, count: value });
  }
  return made;
}
export function g(): number {
  return shadow.count;
}
