// An async arrow function.
const load = async (id: number): Promise<number> => {
  const wait = await Promise.resolve(id);
  return wait;
};
export async function f(ids: readonly number[]): Promise<number[]> {
  const jobs: Promise<number>[] = [];
  for (const id of ids) {
    jobs.push(load(id));
  }
  return await Promise.all(jobs);
}
