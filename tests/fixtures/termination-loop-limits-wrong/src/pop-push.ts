class History {
  readonly #done: string[] = ["a"];
  undo(): number {
    while (this.#done.length > 0) {
      this.#done.pop();
      this.#done.push("b");
    }
    return 1;
  }
}
export const probe = (): unknown => new History().undo();
