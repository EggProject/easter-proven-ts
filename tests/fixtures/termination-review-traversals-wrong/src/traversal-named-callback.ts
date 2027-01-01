function again(value: number, _key: number, all: Set<number>): void {
  all.add(value + 1);
}
export function run(): void {
  new Set<number>([1]).forEach(again);
}
