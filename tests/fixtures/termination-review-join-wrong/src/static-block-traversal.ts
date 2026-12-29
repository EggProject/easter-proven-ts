export class Table {
  static readonly names: Set<number> = new Set([1]);
  static {
    for (const name of Table.names) {
      Table.names.add(name + 1);
    }
  }
}
