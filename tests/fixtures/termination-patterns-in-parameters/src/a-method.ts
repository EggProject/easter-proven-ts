// The pattern stands in a method.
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
class Reader {
  public read({ count }: Box): number {
    return count;
  }
}
export function f(): number {
  const reader = new Reader();
  let sum = 0;
  for (const value of list) {
    sum = sum + value * reader.read(shadow);
  }
  return sum;
}
