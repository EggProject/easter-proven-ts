const all = new Set<number>([1]);
const rows: Set<number>[] = ([] as Set<number>[]).concat(all);
export function run(): number {
  let sum = 0;
  for (const value of all) {
    sum += rows.length + value;
  }
  return sum;
}
