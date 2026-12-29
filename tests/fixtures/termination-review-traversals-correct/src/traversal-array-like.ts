export function run(): number {
  return Array.from({ length: 3 }, (_one: unknown, index: number): number => index).length;
}
