function add(all: URLSearchParams): void {
  all.append("a", "b");
}
function f(text: string): void {
  const all = new URLSearchParams(text);
  for (const pair of all) {
    add(all);
  }
}
f("a=1");

export {};
