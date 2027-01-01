const all = new Set<number>([1]);
const rows: Set<number>[] = ([] as Set<number>[]).concat(all);
export function run(): void {
  for (const value of all) {
    rows[0]?.add(value + 1);
  }
}
