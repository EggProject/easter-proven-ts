// Load adds before its await.
const kept: number[] = [1];
async function load(id: number): Promise<number> {
  kept.push(id);
  await Promise.resolve();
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
