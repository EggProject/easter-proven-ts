// A finally block starts it again with a reader that stops.
export function* g(): Generator<number, void> {
  try {
    yield 1;
  } finally {
    for (const value of g()) {
      break;
    }
  }
}
