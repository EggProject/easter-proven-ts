export function check(form: HTMLFormElement): boolean {
  let isValid = true;
  for (const input of form.querySelectorAll("input")) {
    const isFilled = input.value.trim() !== "";
    input.classList.toggle("wrong", !isFilled);
    input.setAttribute("aria-invalid", String(!isFilled));
    if (!isFilled) {
      isValid = false;
    }
  }
  return isValid;
}
