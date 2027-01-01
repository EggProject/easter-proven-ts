const all = new Set<number>([1]);
const view = new Object(all) as Set<number>;
export function run(): void {
  for (const value of view) {
    all.add(value + 1);
  }
}
