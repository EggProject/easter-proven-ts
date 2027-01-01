class Numbers {
  *[Symbol.iterator](): Generator<number, void> {
    yield* [1].values().flatMap((): Numbers => new Numbers());
  }
}
export function f(): number[] {
  return [1].values().flatMap((): Numbers => new Numbers()).toArray();
}
