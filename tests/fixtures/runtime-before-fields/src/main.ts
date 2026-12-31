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
