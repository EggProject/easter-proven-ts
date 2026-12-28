class History {
  #done: string[] = ["a"];
  undo(): number {
    while (this.#done.length > 0) {
      this.#done.pop();
      this.#done = ["b"];
    }
    return 1;
  }
}
export const probe = (): unknown => new History().undo();
