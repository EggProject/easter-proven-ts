class Own extends HTMLElement {
  public disconnectedCallback(): void {
    document.body.append(document.createElement("my-own"));
    document.body.textContent = "a";
  }
}
customElements.define("my-own", Own);
export {};
