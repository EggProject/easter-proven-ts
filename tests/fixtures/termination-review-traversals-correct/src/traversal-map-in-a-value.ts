const double: (one: number) => number = (one: number): number => one * 2;
export function run(): number {
  return double(2);
}
