// find gives the walked list out of a list of lists.
export function run(): void {
  const list: string[] = ["a"];
  const lists = [list, ["b"]];
  const found = lists.find((one: string[]): boolean => one.length === 1);
  for (const entry of list) {
    found?.push(entry);
  }
}
