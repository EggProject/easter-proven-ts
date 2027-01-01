function* closes(): Generator<number, void> {
  let isLeft = true;
  try {
    yield 1;
    isLeft = false;
  } finally {
    while (isLeft) {}
  }
}

// The reader leaves, and the finally block of the generator runs without an end.
export function endlessFinally(): number {
  for (const value of closes()) {
    return value;
  }

  return 0;
}

export function endlessFinallyOfPattern(): number {
  const [first] = closes();

  return first ?? 0;
}
