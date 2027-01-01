class Jobs {
  readonly #waiting: string[] = [];
  add(job: string): void {
    this.#waiting.push(job);
  }
  run(): boolean {
    let last = false;
    let job: string | undefined;
    while ((job = this.#waiting.shift()) !== undefined) {
      last = true;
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
