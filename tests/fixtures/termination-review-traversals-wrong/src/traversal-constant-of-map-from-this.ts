export function run(): void {
  const list = [1];
  for (const value of list) {
    Array.from(
      [1],
      function (this: number[], one: number): number {
        this.push(value);
        return one;
      },
      list,
    );
  }
}
