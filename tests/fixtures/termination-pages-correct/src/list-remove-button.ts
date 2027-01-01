export function add(list: Element, name: string): void {
  const line = document.createElement("li");
  const button = document.createElement("button");
  button.textContent = "x";
  button.addEventListener("click", (): void => {
    line.remove();
  });
  line.append(name, button);
  list.append(line);
}
