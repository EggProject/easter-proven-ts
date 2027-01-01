// Promises over an index.
async function load(id: number): Promise<number> {
  await Promise.resolve();
  return id;
}
export async function f(ids: readonly number[]): Promise<number> {
  const all: Promise<number>[] = [];
  for (let index = 0; index < ids.length; index++) {
    all.push(load(index));
  }
  const done = await Promise.all(all);
  return done.length;
}
