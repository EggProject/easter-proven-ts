export function f(form: FormData): void {
  for (const [name] of form) {
    form.append(name, "1");
  }
}
