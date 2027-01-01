class Jobs {
  readonly waiting: string[] = [];
  done(job: string): void {
    void job;
  }
  run(): void {
    let job: string | undefined;
    while ((job = this.waiting.shift()) !== undefined) {
      this.done(job);
    }
  }
}
class Again extends Jobs {
  override done(job: string): void {
    this.waiting.push(job);
  }
}
export const probe = (): void => {
  const one = new Again();
  one.waiting.push("a");
  one.run();
};
