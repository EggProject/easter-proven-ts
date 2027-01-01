// The caller can give the Proxy of the module back, whose trap makes the list longer.
interface Box { count: number }
const shared: number[] = [1];
export const shadow: Box = new Proxy({ count: 1 }, { get: (): number => shared.push(1) });
export function total(box: Box): number {
  let sum = 0;
  for (const value of shared) {
    sum = sum + value * box.count;
  }
  return sum;
}
