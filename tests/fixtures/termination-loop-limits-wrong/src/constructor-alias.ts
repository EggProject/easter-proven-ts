class History {
  readonly #done: string[];
  constructor(done: string[]) {
    this.#done = done;
  }
  undo(all: string[]): number {
    while (this.#done.length > 0) {
      this.#done.pop();
      all.push("b");
    }
    return 1;
  }
}
export const probe = (): unknown =>
  (() => {
    const all = ["a"];
    return new History(all).undo(all);
  })();
