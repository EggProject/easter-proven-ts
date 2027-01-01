class List extends Array<number> {}
class Other { public constructor() { run(); } }
export function run(): void {
  (List as any)[Symbol.species] = Other;
  const list: List = new List();
  list.map((value: number): number => value);
}
