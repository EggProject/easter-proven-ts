const base = new Set<number>([1]);
const all = new Object(base) as Set<number>;
export function f(): void {
  for (const value of all) {
    base.add(value + 1);
  }
}
