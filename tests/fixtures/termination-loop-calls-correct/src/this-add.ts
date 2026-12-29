class Book {
  readonly #all: string[] = [];
  add(entry: string): void {
    this.#all.push(entry);
  }
  addAll(entries: readonly string[]): void {
    for (const entry of entries) {
      this.add(entry);
    }
  }
}
export const probe = (): unknown => new Book().addAll(["a"]);
