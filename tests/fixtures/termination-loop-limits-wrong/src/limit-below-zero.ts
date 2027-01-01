class Limiter {
  readonly #times: number[] = [1];
  run(): number {
    while (this.#times.length > -1) {
      this.#times.shift();
    }
    return 1;
  }
}
export const probe = (): unknown => new Limiter().run();
