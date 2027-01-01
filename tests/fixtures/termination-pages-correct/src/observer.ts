export function f(node: Element): void {
  const observer = new MutationObserver((records: MutationRecord[]): void => {
    for (const record of records) {
      console.log(record.type);
    }
  });
  observer.observe(node, { childList: true });
}
