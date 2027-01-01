// A default value runs before the body of the function. It walks the value, so the value is checked for a cycle before it too.
interface Step {
  readonly value: number;
  readonly next?: Step;
}

function sumOf(step: Step): number {
  return step.value + (step.next === undefined ? 0 : sumOf(step.next));
}

export function total(step: Step, sum: number = sumOf(step)): number {
  return sum + sumOf(step);
}

export function onlyInTheDefault(step: Step, sum: number = sumOf(step)): number {
  return sum;
}

export function inAPattern({
  step,
  sum = sumOf(step),
}: {
  readonly step: Step;
  readonly sum?: number;
}): number {
  return sum;
}

export const arrow = (step: Step, sum: number = sumOf(step)): number => sum + sumOf(step);

export function twoSteps(
  first: Step,
  second: Step = { value: sumOf(first) },
  sum: number = sumOf(second),
): number {
  return sum + sumOf(first);
}

export class Sums {
  readonly sum: number;

  constructor(step: Step, sum: number = sumOf(step)) {
    this.sum = sum;
  }
}
