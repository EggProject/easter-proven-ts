// A loop over an index reads a parameter that cannot be the Proxy of the module.
interface Box {
  readonly count: number;
}
const shadow: Box = new Proxy({ count: 1 }, { get: (): number => 2 });
export function f(values: readonly number[], box: Box): number {
  let sum = 0;
  for (let index = 0; index < values.length; index = index + 1) {
    sum = sum + box.count;
  }
  return sum;
}
export function g(): number {
  return shadow.count;
}
