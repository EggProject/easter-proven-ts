import type { PositiveInteger } from "@easter-proven-ts/types";

// With these options TypeScript gives the parameter properties their values and runs the initial values of
// the fields before the body of the constructor (https://github.com/microsoft/TypeScript/issues/45995).
interface Registry {
  count: number;
}
export const shared: Registry = { count: 0 };

export class Direct {
  readonly note: string = "tea";
  readonly saved: number = (shared.count = this.count);
  constructor(readonly count: number) {}
}

export class ByMethod {
  readonly saved: number = this.keep();
  constructor(readonly count: number) {}
  keep(): number {
    shared.count = this.count;
    return 1;
  }
}

export class Optional {
  readonly saved: number = this.count === undefined ? 4 : (shared.count = this.count);
  constructor(readonly count?: number) {}
}

export class PrivateBesideField {
  readonly #first: number = (shared.count = this.count);
  readonly saved: number = this.count;
  constructor(readonly count: number) {}
  sum(): number {
    return this.#first + this.saved;
  }
}

class Base {
  readonly base: number = 1;
}
export class Derived extends Base {
  readonly saved: number = (shared.count = this.count);
  constructor(readonly count: number) {
    super();
  }
}

// The function in the initial value ends where the value ends, and stands before the constructor.
type Counting = (added: PositiveInteger) => PositiveInteger;
export class WithFunction {
  readonly counting: Counting =
    this.count > 0 ? (added: PositiveInteger): PositiveInteger => added : (added: PositiveInteger): PositiveInteger => added;
  constructor(readonly count: number) {}
}

// With this target TypeScript gives a class without a name none from its field.
interface Named {
  readonly name: string;
}
function made(): number {
  return 1;
}
export class WithClass {
  readonly kind: Named = class {
    static readonly made: number = made();
  };
  constructor(readonly count: number) {}
}
