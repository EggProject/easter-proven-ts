const kept: { all: Set<number> } = { all: new Set<number>() };
const list = new Set<number>([1]);
function keep(key: string, value: unknown): unknown {
  if (value instanceof Set) {
    kept.all = value as Set<number>;
  }
  return 1;
}
JSON.stringify(list, keep);
export function run(): void {
  for (const value of list) {
    kept.all.add(value + 1);
  }
}
