// A pattern takes a list apart.
const list: number[] = [1];
function read([left, right]: readonly [number, number]): number {
  return left + right;
}
export function f(): number {
  let sum = 0;
  for (const value of list) {
    sum = sum + read([value, value]);
  }
  return sum;
}
export function g(): number {
  let sum = 0;
  for (let index = 0; index < list.length; index = index + 1) {
    sum = sum + read([1, 2]);
  }
  return sum;
}
export function h(values: Map<string, number>): number {
  let sum = 0;
  for (const [, value] of values) {
    sum = sum + read([value, value]);
  }
  return sum;
}
