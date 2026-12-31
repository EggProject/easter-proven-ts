export function fill(select: HTMLSelectElement, names: readonly string[]): void {
  select.replaceChildren();
  for (const name of names) {
    const option = document.createElement("option");
    option.value = name;
    option.textContent = name;
    select.append(option);
  }
}
