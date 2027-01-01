export function all(): Record<string, string> {
  const found: Record<string, string> = {};
  for (let index = 0; index < localStorage.length; index += 1) {
    const key = localStorage.key(index);
    if (key !== null) {
      found[key] = localStorage.getItem(key) ?? "";
    }
  }
  return found;
}
