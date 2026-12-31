class Own extends HTMLElement {
  public constructor() {
    super();
    document.querySelector("my-own")?.cloneNode(true);
  }
}
customElements.define("my-own", Own);
export {};
