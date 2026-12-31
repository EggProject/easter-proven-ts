export function f(): string[] {
  const all: string[] = [];
  for (let index = 0; index < localStorage.length; index += 1) {
    all.push(localStorage.key(index) ?? "");
  }
  return all;
}
