const steps: (() => number)[] = [];
function again(): number {
  return steps
    .map((step: () => number): (() => number) => step)
    .reduce((sum: number, step: () => number): number => sum + step(), 0);
}
steps.push(again);
export function run(): number {
  return again();
}
