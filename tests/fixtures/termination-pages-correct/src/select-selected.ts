export function selected(select: HTMLSelectElement): string[] {
  return Array.from(select.selectedOptions, (option: HTMLOptionElement): string => option.value);
}
