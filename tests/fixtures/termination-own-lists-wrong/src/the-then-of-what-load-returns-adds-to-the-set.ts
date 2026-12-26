// The then of what load returns adds to the Set.
const kept = new Set<number>([1]);
const loud = {
  get then(): undefined {
    kept.add(kept.size + 1);
    return undefined;
  },
};
async function load(id: number): Promise<object> {
  return loud;
}
function read(ids: ReadonlySet<number>): number {
  const all: Promise<object>[] = [];
  for (const id of ids) {
    all.push(load(id));
  }
  return all.length;
}
export function f(): number {
  return read(kept);
}
