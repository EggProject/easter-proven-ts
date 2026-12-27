// The field holds the list that the constructor got.
export class Store {
  public constructor(private readonly all: string[]) {}
  public addAll(list: readonly string[]): void {
    for (const entry of list) {
      this.all.push(entry);
    }
  }
}
export function run(): void {
  const list = ["a"];
  new Store(list).addAll(list);
}
