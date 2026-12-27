// Reflect.apply runs push of the library behind the type any, so the list is its own row.
export function run(): void {
  const list: number[][] = [[1]];
  const open: any = list;
  Reflect.apply(open.push, open, [list]);
  for (const row of list) {
    row.push(1);
  }
}
