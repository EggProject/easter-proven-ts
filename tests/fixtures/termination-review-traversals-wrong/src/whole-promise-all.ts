function* g(): Generator<any> {
  while (true) {
    yield 1;
  }
}
export function f(): unknown {
  return Promise.all(g() as any);
}
