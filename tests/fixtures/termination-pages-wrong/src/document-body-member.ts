class Own extends HTMLElement {
  public connectedCallback(): void {
    document.body = document.createElement("body");
    document.body.append(document.createElement("my-own"));
  }
}
customElements.define("my-own", Own);
export {};
