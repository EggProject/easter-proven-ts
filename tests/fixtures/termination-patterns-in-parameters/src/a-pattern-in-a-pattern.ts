// The inner pattern runs the getter.
const list: number[] = [1];
interface Box {
  readonly inner: { readonly count: number };
}
export const shadow: Box = {
  inner: {
    get count(): number {
      list.push(1);
      return 2;
    },
  },
};
function read({ inner: { count } }: Box): number {
  return count;
}
export function f(): number {
  let sum = 0;
  for (const value of list) {
    sum = sum + value * read(shadow);
  }
  return sum;
}
