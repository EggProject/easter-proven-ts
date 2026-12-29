export function* walk(isDeep: boolean): Generator<number, void> {
  isDeep && [...walk(isDeep)];
  yield 1;
}
