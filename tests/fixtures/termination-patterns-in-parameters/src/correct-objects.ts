// A pattern takes a plain object apart.
const list: number[] = [1];
interface Box {
  readonly count: number;
}
function read({ count }: Box): number {
  return count;
}
export function f(): number {
  let sum = 0;
  for (const value of list) {
    sum = sum + value * read({ count: 1 });
  }
  return sum;
}
export function g(): number {
  let sum = 0;
  for (let index = 0; index < list.length; index = index + 1) {
    sum = sum + read({ count: 1 });
  }
  return sum;
}
