function* g(): Generator<number> {
  while (true) {
    yield 1;
  }
}
export function f(): unknown {
  return g().take(1e999).toArray();
}
