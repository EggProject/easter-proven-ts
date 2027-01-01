function* g(): Generator<number> {
  while (true) {
    yield 1;
  }
}
export function f(): unknown {
  return g().drop(1e999).next();
}
