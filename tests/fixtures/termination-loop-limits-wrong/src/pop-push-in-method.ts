class History {
  readonly #done: string[] = ["a"];
  #more(): void {
    this.#done.push("b");
  }
  undo(): number {
    while (this.#done.length > 0) {
      this.#done.pop();
      this.#more();
    }
    return 1;
  }
}
export const probe = (): unknown => new History().undo();
