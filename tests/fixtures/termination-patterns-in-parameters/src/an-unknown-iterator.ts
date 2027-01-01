// A pattern and a spread run an iterator that is not known.
export function f(all: Iterable<number>): number {
  let sum = 0;
  for (const value of [1, 2]) {
    const [count] = all;
    sum = sum + value * (count ?? 0);
  }
  return sum;
}
export function g(list: number[], all: Iterable<number>): number {
  let sum = 0;
  for (const value of list) {
    const [count] = all;
    sum = sum + value * (count ?? 0);
  }
  return sum;
}
export function h(list: number[], all: Iterable<number>): number {
  let sum = 0;
  for (const value of list) {
    const made = [...all];
    sum = sum + value * made.length;
  }
  return sum;
}
export function k(list: number[], pick: () => Iterable<number>): number {
  let sum = 0;
  for (const value of list) {
    const [first] = pick();
    sum = sum + value * (first ?? 0);
  }
  return sum;
}
