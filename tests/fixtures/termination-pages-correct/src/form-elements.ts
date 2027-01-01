export function disable(form: HTMLFormElement): void {
  for (const element of form.elements) {
    element.setAttribute("disabled", "");
  }
}
