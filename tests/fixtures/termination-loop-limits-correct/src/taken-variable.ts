class Jobs {
  readonly #waiting: string[] = [];
  add(job: string): void {
    this.#waiting.push(job);
  }
  run(): boolean {
    let last = false;
    let job = this.#waiting.shift();
    while (job !== undefined) {
      last = true;
      job = this.#waiting.shift();
    }
    return last;
  }
}
export const probe = (): unknown =>
  ((): unknown => {
    const one = new Jobs();
    one.add("a");
    return one.run();
  })();
