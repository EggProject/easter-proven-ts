// The same loop, whose Set grows, in every place where code can stand: each one is reported.
const known = new Set<number>([1]);
for (const value of known) {
  known.add(value + 1);
}

export function inFunction(): void {
  const all = new Set<number>([1]);
  for (const value of all) {
    all.add(value + 1);
  }
}

export const inArrow = (): void => {
  const all = new Set<number>([1]);
  for (const value of all) {
    all.add(value + 1);
  }
};

export function inCallbackOfMap(list: number[]): number[] {
  return list.map((start: number): number => {
    const all = new Set<number>([start]);
    for (const value of all) {
      all.add(value + 1);
    }

    return all.size;
  });
}

export function inCallbackOfForEach(list: number[]): void {
  list.forEach((start: number): void => {
    const all = new Set<number>([start]);
    for (const value of all) {
      all.add(value + 1);
    }
  });
}

export function inOtherLoops(): void {
  for (let start = 0; start < 3; start += 1) {
    if (start > 1) {
      const all = new Set<number>([start]);
      for (const value of all) {
        all.add(value + 1);
      }
    }
  }
}

export function besideBreak(): void {
  for (let start = 0; start < 3; start += 1) {
    if (start === 2) {
      break;
    }
    const all = new Set<number>([start]);
    for (const value of all) {
      all.add(value + 1);
    }
  }
}

export function* inGenerator(): Generator<number, void> {
  const all = new Set<number>([1]);
  for (const value of all) {
    all.add(value + 1);
  }
  yield all.size;
}

export function* withRareYield(): Generator<number, void> {
  const all = new Set<number>([1]);
  for (const value of all) {
    all.add(value + 1);
    if (value > 5) {
      yield value;
    }
  }
}

export async function inAsynchronousFunction(): Promise<void> {
  const all = new Set<number>([1]);
  for (const value of all) {
    all.add(value + 1);
  }
}

export class Places {
  public static total = 0;

  public readonly inField: () => void = (): void => {
    const all = new Set<number>([1]);
    for (const value of all) {
      all.add(value + 1);
    }
  };

  public constructor() {
    const all = new Set<number>([1]);
    for (const value of all) {
      all.add(value + 1);
    }
  }

  public get inGetter(): number {
    const all = new Set<number>([1]);
    for (const value of all) {
      all.add(value + 1);
    }

    return all.size;
  }

  public inMethod(): void {
    const all = new Set<number>([1]);
    for (const value of all) {
      all.add(value + 1);
    }
  }
}

export function behindReturn(isDone: boolean): void {
  if (isDone) {
    return;
  }
  const all = new Set<number>([1]);
  for (const value of all) {
    all.add(value + 1);
  }
}

export function inCatch(text: string): void {
  try {
    JSON.parse(text);
  } catch {
    const all = new Set<number>([1]);
    for (const value of all) {
      all.add(value + 1);
    }
  }
}

export function byForEach(): void {
  const all = new Set<number>([1]);
  all.forEach((value: number): void => {
    all.add(value + 1);
  });
}
