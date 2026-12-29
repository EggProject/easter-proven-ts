function* naturals(): Generator<number> {
  let next = 0;
  while (true) {
    yield next;
    next += 1;
  }
}
function all(): void {
  for (const value of naturals()) {
    if (value === 3) {
      throw new Error("three");
    }
  }
}
try {
  all();
} catch {
  console.log("three");
}

export {};
