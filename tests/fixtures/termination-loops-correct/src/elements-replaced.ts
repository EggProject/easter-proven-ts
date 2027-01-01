// Every loop empties a list, and writes to an element only where the list has it.

export function theLastOneMoves(heap: readonly number[]): number {
  const waiting = [...heap];
  let sum = 0;
  while (waiting.length > 0) {
    const last = waiting.pop() ?? 0;
    sum += last;
    if (waiting.length > 0) {
      waiting[0] = last;
    }
  }
  return sum;
}

export function writtenFirst(): void {
  const queue = [1, 2];
  while (queue.length > 0) {
    queue[0] = 3;
    queue.pop();
  }
}

export function leftWhenEmpty(): number {
  const queue = [1, 2];
  let sum = 0;
  while (queue.length > 0) {
    const last = queue.pop() ?? 0;
    if (queue.length === 0) {
      break;
    }

    queue[0] = last;
    sum += last;
  }
  return sum;
}

export function inTheOtherBranch(): number {
  const queue = [1, 2];
  let empty = 0;
  while (queue.length > 0) {
    queue.pop();
    if (queue.length < 1) {
      empty += 1;
    } else {
      queue[0] = 1;
    }
  }
  return empty;
}

export function twoElements(): void {
  const queue = [1, 2, 3];
  while (queue.length > 0) {
    queue.shift();
    if (queue.length > 1) {
      [queue[0], queue[1]] = [queue[1] ?? 0, queue[0] ?? 0];
    }
  }
}

export function behindAnOperator(): void {
  const queue = [1, 2];
  while (queue.length !== 0) {
    queue.pop();
    queue.length > 0 && (queue[0] = 1);
  }
}

export function filledAndRead(): number {
  const steps: number[] = [];
  while (steps.length < 3) {
    steps.push(1);
    steps.map((one: number): number => one + 1);
  }
  return steps.length;
}
