// Promises.
async function load(id: number): Promise<number> {
  await Promise.resolve();
  return id;
}
export async function f(ids: readonly number[]): Promise<number> {
  const all: Promise<number>[] = [];
  for (const id of ids) {
    all.push(load(id));
  }
  const done = await Promise.all(all);
  return done.length;
}
