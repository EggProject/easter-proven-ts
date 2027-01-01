export function show(list: Element): void {
  new URLSearchParams(location.search).forEach((value: string, name: string): void => {
    list.append(`${name}=${value}`);
  });
}
