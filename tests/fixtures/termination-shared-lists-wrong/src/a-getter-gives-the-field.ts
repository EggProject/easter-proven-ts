// The getter of the class gives the private list to its own method.
export class Store {
  private all: string[] = ["a"];
  public get list(): readonly string[] {
    return this.all;
  }
  public addAll(list: readonly string[]): void {
    for (const entry of list) {
      this.all.push(entry);
    }
  }
}
export function run(): void {
  const store = new Store();
  store.addAll(store.list);
}
