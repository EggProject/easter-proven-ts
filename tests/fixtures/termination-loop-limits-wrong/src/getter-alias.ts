class History {
  readonly #done: string[] = ["a"];
  get done(): string[] {
    return this.#done;
  }
  undo(): number {
    const all = this.done;
    while (this.#done.length > 0) {
      this.#done.pop();
      all.push("b");
    }
    return 1;
  }
}
export const probe = (): unknown => new History().undo();
