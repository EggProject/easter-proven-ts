export function f(values: Set<number>): void {
  for (const value of values) {
    (new Object(values) as Set<number>).add(value + 1);
  }
}
