class History {
  readonly #done: string[] = ["a"];
  undo(run: (name: string | undefined) => void): number {
    while (this.#done.length > 0) {
      run(this.#done.pop());
    }
    return 1;
  }
  more = (): void => {
    this.#done.push("b");
  };
}
export const probe = (): unknown =>
  (() => {
    const one = new History();
    return one.undo((): void => {
      one.more();
    });
  })();
