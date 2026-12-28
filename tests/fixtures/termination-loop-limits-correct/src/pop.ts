class History {
  readonly #done: string[] = [];
  do(name: string): void {
    this.#done.push(name);
  }
  undo(): number {
    while (this.#done.length > 0) {
      this.#done.pop();
    }
    return 1;
  }
}
export const probe = (): unknown =>
  ((): unknown => {
    const one = new History();
    one.do("a");
    return one.undo();
  })();
