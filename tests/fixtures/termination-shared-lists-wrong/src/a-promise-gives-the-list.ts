// The promise that new makes gives the walked list, and await reads it from there.
export async function run(names: string[]): Promise<void> {
  const same = await new Promise<string[]>((resolve: (list: string[]) => void): void => {
    resolve(names);
  });
  for (const name of names) {
    same.push(name);
  }
}
