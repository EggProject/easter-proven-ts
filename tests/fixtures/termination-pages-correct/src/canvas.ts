export function draw(canvas: HTMLCanvasElement, values: readonly number[]): void {
  const context = canvas.getContext("2d");
  if (context === null) {
    return;
  }
  context.fillStyle = "red";
  values.forEach((value: number, index: number): void => {
    context.fillRect(index * 10, 0, 8, value);
  });
}
