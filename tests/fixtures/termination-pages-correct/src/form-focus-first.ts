export function focusFirst(form: HTMLFormElement): void {
  for (const input of form.querySelectorAll("input")) {
    if (input.value === "") {
      input.focus();
      return;
    }
  }
}
