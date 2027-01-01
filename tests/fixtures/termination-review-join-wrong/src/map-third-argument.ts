const steps: (() => number)[] = [];
function again(): number {
  return steps
    .map(
      (
        _step: () => number,
        _index: number,
        all: (() => number)[],
      ): (() => number)[] => all,
    )
    .reduce(
      (sum: number, all: (() => number)[]): number => sum + (all[0]?.() ?? 0),
      0,
    );
}
steps.push(again);
export function run(): number {
  return again();
}
