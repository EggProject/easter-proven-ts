export function start(tabs: NodeListOf<HTMLElement>, panels: NodeListOf<HTMLElement>): void {
  tabs.forEach((tab: HTMLElement): void => {
    tab.addEventListener("click", (): void => {
      for (const other of tabs) {
        other.classList.remove("active");
      }
      tab.classList.add("active");
      panels.forEach((panel: HTMLElement): void => {
        panel.hidden = panel.id !== tab.dataset["panel"];
      });
    });
  });
}
