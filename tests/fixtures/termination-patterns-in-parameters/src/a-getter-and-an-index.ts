// A pattern in a parameter runs a getter while the loop runs over an index.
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
  for (let index = 0; index < list.length; index = index + 1) {
    sum = sum + read(shadow);
  }
  return sum;
}
