export function values(form: HTMLFormElement): Record<string, string> {
  const all: Record<string, string> = {};
  for (const [name, value] of new FormData(form)) {
    all[name] = String(value);
  }
  return all;
}
