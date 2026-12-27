// concat takes the walked list out of a list of lists.
export function run(): void {
  const list: string[] = ["a"];
  const lists: string[][] = ([] as string[][]).concat([list]);
  for (const entry of list) {
    lists[0]?.push(entry);
  }
}
