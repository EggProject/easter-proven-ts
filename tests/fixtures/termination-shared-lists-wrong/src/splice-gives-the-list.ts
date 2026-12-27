// splice takes the walked list out of a list of lists.
export function run(): void {
  const list: string[] = ["a"];
  const lists = [list];
  const taken = lists.splice(0, 1);
  for (const entry of list) {
    taken[0]?.push(entry);
  }
}
