// The wrong twin of a default value that walks a parameter: the program gives a value that contains itself.
interface Step {
  readonly value: number;
  following?: Step;
}

function sumOf(step: Step): number {
  return step.value + (step.following === undefined ? 0 : sumOf(step.following));
}

function total(step: Step, sum: number = sumOf(step)): number {
  return sum;
}

export function ofItself(): number {
  const step: Step = { value: 1 };
  step.following = step;
  return total(step);
}
