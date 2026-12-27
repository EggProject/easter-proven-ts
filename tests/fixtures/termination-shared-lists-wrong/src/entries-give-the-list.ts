// entries of a list of lists gives the walked list.
export function run(): void {
  const list: string[] = ["a"];
  for (const [, inner] of [list].entries()) {
    for (const entry of list) {
      inner.push(entry);
    }
  }
}
