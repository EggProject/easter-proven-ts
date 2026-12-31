export function toAddress(form: HTMLFormElement): string {
  const parameters = new URLSearchParams();
  for (const [name, value] of new FormData(form)) {
    if (typeof value === "string") {
      parameters.append(name, value);
    }
  }
  return parameters.toString();
}
