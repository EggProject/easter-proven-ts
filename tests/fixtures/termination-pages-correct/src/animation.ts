export function start(box: HTMLElement): void {
  let left = 0;
  const step = (): void => {
    left += 1;
    box.style.left = `${String(left)}px`;
    if (left < 100) {
      requestAnimationFrame(step);
    }
  };
  requestAnimationFrame(step);
}
