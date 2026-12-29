function* g(): Generator<any> {
  while (true) {
    yield 1;
  }
}
export function f(): unknown {
  return new Uint8Array(g() as any);
}
