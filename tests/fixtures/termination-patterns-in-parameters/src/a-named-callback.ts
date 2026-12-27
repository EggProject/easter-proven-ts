// The callback has a name.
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
const read = ({ count }: Box): number => count;
export function f(): number {
  let sum = 0;
  for (let index = 0; index < list.length; index = index + 1) {
    sum = sum + boxes.map(read).length;
  }
  return sum;
}
export function g(): number {
  let sum = 0;
  for (const value of list) {
    sum = sum + value + boxes.map(read).length;
  }
  return sum;
}
