function* g(): Generator<any> {
  while (true) {
    yield ["a", "b"];
  }
}
export function f(): unknown {
  return Object.fromEntries(g() as any);
}
