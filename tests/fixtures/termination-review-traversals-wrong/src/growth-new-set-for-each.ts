export function run(): void {
  new Set<number>([1]).forEach((value: number, key: number, all: Set<number>): void => {
    all.add(value + 1);
  });
}
