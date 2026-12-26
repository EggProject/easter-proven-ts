// A default value reads the generator.
export function* g(all: number[] = [...g()]): Generator<number, void> {
  yield 1;
  yield* g();
}
