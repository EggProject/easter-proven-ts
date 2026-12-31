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

// The decorator of a method moves a private field into the constructor too: TypeScript gives the parameter
// property an initial value that runs what the decorator asked for.
type Decorator = (value: unknown, context: DecoratorContext) => void;
const kept: Decorator = (value: unknown, context: DecoratorContext): void => {
  value;
  context;
};
export class PrivateBesideDecorator {
  readonly #saved: number = (shared.count = this["count"]);
  constructor(readonly count: number) {}
  @kept
  saved(): number {
    return this.#saved;
  }
}

// Without a decorator of a member the private field stays in the class, and the property has no value yet.
@kept
export class PrivateInDecoratedClass {
  readonly #saved: boolean = this["count"] === undefined;
  constructor(readonly count: number) {}
  saved(): boolean {
    return this.#saved;
  }
}

// The function that a decorator returns runs with the initial value and gets the object.
interface Counted {
  readonly count: unknown;
}
type Initial = (this: Counted, given: number) => number;
const initial = (value: undefined, context: ClassFieldDecoratorContext<Counted, number>): Initial => {
  value;
  context;
  return function first(this: Counted, given: number): number {
    shared.count = this.count === 2 ? 2 : 9;
    return given;
  };
};
export class DecoratedField {
  @initial readonly saved: number = 1;
  constructor(readonly count: number) {}
}

// It also runs for a field without an initial value.
type Unset = (this: Counted, given: number | undefined) => number | undefined;
const unset = (value: undefined, context: DecoratorContext): Unset => {
  value;
  context;
  return function first(this: Counted, given: number | undefined): number | undefined {
    shared.count = this.count === 2 ? 2 : 9;
    return given;
  };
};
export class DecoratedWithoutValue {
  @unset readonly saved?: number;
  constructor(readonly count: number) {}
}
export class DecoratedWithPromise {
  @unset saved!: number | undefined;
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

// A function gets none behind a decorator.
export class WithDecoratedFunction {
  @kept readonly counting: Counting = (added: PositiveInteger): PositiveInteger => added;
  constructor(readonly count: number) {}
}
