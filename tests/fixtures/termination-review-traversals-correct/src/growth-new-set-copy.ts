const all = new Set<number>([1]);
const view = new Set<number>(all);
export function run(): number {
  for (const value of view) {
    all.add(value + 1);
  }
  return all.size;
}
