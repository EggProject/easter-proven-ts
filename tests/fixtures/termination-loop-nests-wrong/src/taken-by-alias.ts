class Jobs {
  readonly waiting: string[] = [];
  run(): void {
    const all = this.waiting;
    let job: string | undefined;
    while ((job = this.waiting.shift()) !== undefined) {
      all.push(job);
    }
  }
}
export const probe = (): void => {
  const one = new Jobs();
  one.waiting.push("a");
  one.run();
};
