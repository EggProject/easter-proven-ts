export function filter(name: string): void {
  const address = new URL(location.href);
  address.searchParams.set("name", name);
  history.replaceState(null, "", address);
}
