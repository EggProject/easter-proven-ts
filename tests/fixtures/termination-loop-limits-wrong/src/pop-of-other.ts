class History {
  readonly #done: string[] = ["a"];
  undo(other: History): number {
    while (this.#done.length > 0) {
      other.#done.pop();
    }
    return 1;
  }
}
export const probe = (): unknown => new History().undo(new History());
