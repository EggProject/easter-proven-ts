export class Table {
  static readonly squares: number[] = [];
  static {
    for (let index = 0; index < 10; index += 1) {
      Table.squares.push(index * index);
    }
  }
}
