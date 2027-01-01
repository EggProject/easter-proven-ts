import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const actions = {
  arrow: (): PositiveOrZeroNumber => {
    let going = true;
    while (going) {}
    return 1;
  },
  method(): PositiveOrZeroNumber {
    for (;;) {}
  },
  get accessor(): PositiveOrZeroNumber {
    for (;;) {}
  },
  set accessor(value: PositiveOrZeroNumber) {
    for (;;) {}
  },
  nested: {
    inner: function (): PositiveOrZeroNumber {
      for (;;) {}
    },
  },
};

export class Machine {
  static readonly started: () => PositiveOrZeroNumber = (): PositiveOrZeroNumber => {
    for (;;) {}
  };

  readonly field: () => PositiveOrZeroNumber = (): PositiveOrZeroNumber => {
    for (;;) {}
  };

  constructor() {
    for (;;) {}
  }

  static create(): PositiveOrZeroNumber {
    for (;;) {}
  }

  get state(): PositiveOrZeroNumber {
    for (;;) {}
  }

  set state(value: PositiveOrZeroNumber) {
    for (;;) {}
  }

  run(): PositiveOrZeroNumber {
    for (;;) {}
  }

  #hidden(): PositiveOrZeroNumber {
    for (;;) {}
  }

  open(): PositiveOrZeroNumber {
    return this.#hidden();
  }
}

export const Anonymous = class {
  run(): PositiveOrZeroNumber {
    for (;;) {}
  }
};

export function outer(): PositiveOrZeroNumber {
  function inner(): PositiveOrZeroNumber {
    for (;;) {}
  }
  return inner();
}

export function callback(values: readonly number[]): readonly number[] {
  return values.map((value: number): number => {
    for (;;) {}
  });
}

export function eachCallback(values: readonly number[]): void {
  values.forEach((value: number): void => {
    while (value === value) {}
  });
}

export function sortCallback(values: readonly number[]): readonly number[] {
  return [...values].sort((left: number, right: number): number => {
    for (;;) {}
  });
}

export function defaultValue(
  value: () => PositiveOrZeroNumber = (): PositiveOrZeroNumber => {
    for (;;) {}
  },
): PositiveOrZeroNumber {
  return value();
}

export function immediately(): PositiveOrZeroNumber {
  return ((): PositiveOrZeroNumber => {
    for (;;) {}
  })();
}

export function insideTry(): PositiveOrZeroNumber {
  try {
    for (;;) {}
  } catch {
    for (;;) {}
  } finally {
    for (;;) {}
  }
}

export function insideSwitch(kind: PositiveOrZeroNumber): PositiveOrZeroNumber {
  switch (kind) {
    case 1:
      for (;;) {}
    default:
      while (true) {}
  }
}

export function insideLoops(values: readonly number[]): PositiveOrZeroNumber {
  for (const value of values) {
    while (value === value) {}
  }
  for (let index = 0; index < 3; index++) {
    do {} while (index < 5);
  }
  return 1;
}

export async function asynchronous(): Promise<PositiveOrZeroNumber> {
  for (;;) {}
}

export function generic<Value>(value: Value): Value {
  for (;;) {}
}

export function labeled(): PositiveOrZeroNumber {
  outer: for (;;) {
    for (;;) {
      continue outer;
    }
  }
}

export namespace Inside {
  export function run(): PositiveOrZeroNumber {
    for (;;) {}
  }
}
