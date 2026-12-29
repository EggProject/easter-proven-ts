class Limiter {
  readonly #times: number[] = [];
  add(now: number): number {
    this.#times.push(now);
    while (this.#times.length > 0 && (this.#times[0] ?? 0) < now) {
      this.#times.shift();
    }
    return 1;
  }
}
export const probe = (): unknown => new Limiter().add(1);
