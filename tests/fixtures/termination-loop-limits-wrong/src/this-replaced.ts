class Queue {
  readonly #all: string[] = ["a"];
  run(next: Queue): number {
    let current: Queue = this;
    while (current.#all.length > 0) {
      current.#all.pop();
      if (current.#all.length === 0) {
        current = new Queue();
      }
    }
    return next.#all.length;
  }
}
export const probe = (): unknown => new Queue().run(new Queue());
