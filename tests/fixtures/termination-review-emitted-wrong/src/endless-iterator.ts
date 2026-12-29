class Many { public *[Symbol.iterator](): Generator<number, void, unknown> { while (true) { yield 1; } } }
export function run(holder: { items: Many }): number {
  let a: number[] = [];
  ({ items: [...a] } = holder);
  return a.length;
}
export function go(): number { return run({ items: new Many() }); }
