// The pattern stands in a callback.
const list: number[] = [1];
interface Box {
  readonly count: number;
}
export const boxes: Box[] = [
  {
    get count(): number {
      list.push(1);
      return 2;
    },
  },
];
export function f(): number {
  let sum = 0;
  for (const value of list) {
    sum = sum + value * boxes.map(({ count }: Box): number => count).length;
  }
  return sum;
}
