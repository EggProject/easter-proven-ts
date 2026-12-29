function f(text: string): void {
  const all = new URLSearchParams(text);
  for (const [name, value] of all) {
    all.append(name, value);
  }
}
f("a=1");

export {};
