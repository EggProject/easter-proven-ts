import type { PositiveInteger } from "@easter-proven-ts/types";

// The checks of the parameter properties stand before these fields too, but the build stops, because
// nothing proves that a decorator ends (https://github.com/EggProject/easter-proven-ts/issues/44).
interface Registry {
  count: number;
}
export const shared: Registry = { count: 0 };
type Counting = (added: PositiveInteger) => PositiveInteger;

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

// A function gets none behind a decorator.
export class WithDecoratedFunction {
  @kept readonly counting: Counting = (added: PositiveInteger): PositiveInteger => added;
  constructor(readonly count: number) {}
}
