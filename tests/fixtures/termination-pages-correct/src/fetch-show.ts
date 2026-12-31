export async function load(list: Element): Promise<void> {
  const answer = await fetch("/names");
  const names: unknown = await answer.json();
  if (Array.isArray(names)) {
    list.textContent = names.join(", ");
  }
}
