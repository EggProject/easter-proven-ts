// The generator gives the walked list back.
function* lists(list: string[]): Generator<string[]> {
  yield list;
}
export function run(): void {
  const list: string[] = ["a"];
  for (const same of lists(list)) {
    for (const entry of list) {
      same.push(entry);
    }
  }
}
