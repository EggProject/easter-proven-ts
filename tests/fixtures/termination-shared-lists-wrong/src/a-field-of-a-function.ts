// The field of a function holds the walked list.
function put(list: readonly string[]): void {
  for (const entry of list) {
    put.all.push(entry);
  }
}
put.all = [] as string[];
export function run(): void {
  const list: string[] = ["a"];
  put.all = list;
  put(list);
}
