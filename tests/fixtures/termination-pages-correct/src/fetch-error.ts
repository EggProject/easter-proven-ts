export async function load(box: HTMLElement): Promise<void> {
  box.classList.add("loading");
  try {
    const answer = await fetch("/a");
    box.textContent = await answer.text();
  } catch (caught) {
    box.textContent = String(caught);
  } finally {
    box.classList.remove("loading");
  }
}
