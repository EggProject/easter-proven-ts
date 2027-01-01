class Jobs {
  readonly #waiting: string[] = ["a"];
  run(): number {
    let job = this.#waiting.shift();
    while (job !== undefined) {
      this.#waiting.push("b");
      job = this.#waiting.shift();
    }
    return 1;
  }
}
export const probe = (): unknown => new Jobs().run();
