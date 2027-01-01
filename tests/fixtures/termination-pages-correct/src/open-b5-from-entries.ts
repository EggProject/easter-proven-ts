export function f(form: FormData): Record<string, unknown> {
  return Object.fromEntries(form.entries());
}
