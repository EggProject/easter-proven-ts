export function run(): void {
  const list = [1];
  for (const [, value] of list.entries()) {
    list[value] = value + 1;
  }
}
