// The object gets another method that gives the walked list.
export class Store {
  public all: string[] = [];
  public pick(): string[] {
    return [];
  }
  public addAll(list: readonly string[]): void {
    for (const entry of list) {
      this.pick().push(entry);
    }
  }
}
export function run(): void {
  const list = ["a"];
  const store = new Store();
  store.pick = (): string[] => list;
  store.addAll(list);
}
