// Every loop takes an element away and puts one back, in a form that is not the plain push.

const lengthAsNumber = "length" as unknown as number;

export function atANumber(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    queue.pop();
    queue[0] = 1;
  }
}

export function atANumberInAPattern(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    queue.shift();
    [queue[0]] = [1];
  }
}

export function atANumberOfAnObjectPattern(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    queue.shift();
    ({ first: queue[0] } = { first: 1 });
  }
}

export function behindAWrongGuard(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    queue.pop();
    if (queue.length >= 0) {
      queue[0] = 1;
    }
  }
}

export function behindAGuardForAnotherElement(): void {
  const queue: number[] = [1, 2];
  while (queue.length > 0) {
    queue.pop();
    if (queue.length > 0) {
      queue[1] = 1;
    }
  }
}

export function takenBehindTheGuard(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    if (queue.length > 0) {
      queue.pop();
      queue[0] = 1;
    }
  }
}

export function takenByTheRightSide(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    if (queue.length > 0) {
      queue[0] = queue.pop() ?? 1;
    }
  }
}

export function takenByTheConditionItself(): void {
  const queue: number[] = [1, 2];
  while (queue.length > 0) {
    if (queue.length > 0 && queue.pop() !== undefined) {
      queue[0] = 1;
    }
  }
}

export function takenByTheRoundBefore(): void {
  const queue: number[] = [1, 2];
  while (queue.length > 0) {
    if (queue.length > 0) {
      for (let step = 0; step < 3; step++) {
        queue[0] = 1;
        queue.pop();
      }

      queue[0] = 1;
    }
  }
}

export function withElementsOfASet(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    queue.pop();
    queue.push(...new Set([1]));
  }
}

export function inFrontWithElementsOfASet(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    queue.pop();
    queue.unshift(...new Set([1]));
  }
}

export function byAnIndex(): number {
  const values: number[] = [1];
  let sum = 0;
  for (let index = 0; index < values.length; index++) {
    values.push(...new Set([1]));
    sum += 1;
  }
  return sum;
}

export function withASpliceOfASet(): void {
  const queue: number[] = [1];
  while (queue.length > 0) {
    queue.pop();
    queue.splice(0, 0, ...new Set([1]));
  }
}

export function takenAgainByASplice(): void {
  const values: number[] = [];
  while (values.length < 3) {
    values.push(1);
    values.splice(0, 1, ...new Set<number>());
  }
}

export function theLengthInAPattern(): void {
  const values: number[] = [];
  while (values.length < 3) {
    values.push(1);
    [values["length"]] = [0];
  }
}

export function theLengthBehindAnAssertion(): void {
  const values: number[] = [];
  while (values.length < 3) {
    values.push(1);
    values[lengthAsNumber] = 0;
  }
}

export function aTakenVariable(): void {
  const queue: number[] = [1];
  let next = queue.pop();
  while (next !== undefined) {
    queue[0] = 1;
    next = queue.pop();
  }
}

export function byATaggedTemplate(): void {
  const queue: unknown[] = [1];
  while (queue.length > 0) {
    queue.pop();
    queue.push`text`;
  }
}
