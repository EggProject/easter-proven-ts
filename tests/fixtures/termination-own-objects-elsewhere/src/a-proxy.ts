// A loop reads a field of a parameter that cannot be the Proxy of the module.
interface Box {
  count: number;
}
const shadow: Box = new Proxy({ count: 1 }, { get: (): number => 2 });
export function f(values: number[], box: Box): number {
  let sum = 0;
  for (const value of values) {
    sum = sum + value * box.count;
  }
  return sum;
}
export function g(): number {
  return shadow.count;
}
