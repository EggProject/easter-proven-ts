class Jobs {
  readonly #waiting: string[] = [];
  add(job: string): void {
    this.#waiting.push(job);
  }
  run(): void {
    let job = this.#waiting.shift();
    while (job !== undefined) {
      if (job === "b") {
        job = this.#waiting.shift();
      }
    }
  }
}
export const probe = (): void => {
  const one = new Jobs();
  one.add("a");
  one.run();
};
