// Load adds after its await, and the loop waits.
const kept: number[] = [1];
async function load(id: number): Promise<number> {
  await Promise.resolve();
  kept.push(id);
  return id;
}
async function read(ids: readonly number[]): Promise<number> {
  const all: Promise<number>[] = [];
  for (const id of ids) {
    all.push(load(id));
    await Promise.resolve();
  }
  return all.length;
}
export async function f(): Promise<number> {
  return await read(kept);
}
