export function start(cart: HTMLElement, count: HTMLElement): void {
  cart.addEventListener("changed", (): void => {
    count.textContent = String(cart.children.length);
  });
  cart.append(document.createElement("li"));
  cart.dispatchEvent(new CustomEvent("changed"));
}
