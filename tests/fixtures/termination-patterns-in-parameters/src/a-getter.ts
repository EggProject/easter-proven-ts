// A pattern in a parameter runs a getter that adds to the list.
const list: number[] = [1];
interface Box {
  readonly count: number;
}
export const shadow: Box = {
  get count(): number {
    list.push(1);
    return 2;
  },
};
function read({ count }: Box): number {
  return count;
}
export function f(): number {
  let sum = 0;
  for (const value of list) {
    sum = sum + value * read(shadow);
  }
  return sum;
}
