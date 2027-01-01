// The then of what load waits for is a getter that adds.
const kept: number[] = [1];
const loud = {
  get then(): undefined {
    kept.push(1);
    return undefined;
  },
};
async function load(id: number): Promise<number> {
  await loud;
  return id;
}
function read(ids: readonly number[]): number {
  const all: Promise<number>[] = [];
  for (const id of ids) {
    all.push(load(id));
  }
  return all.length;
}
export function f(): number {
  return read(kept);
}
