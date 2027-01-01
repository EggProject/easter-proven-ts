export function f(url: URL): void {
  for (const [name, value] of url.searchParams) {
    console.log(name, value);
  }
}
