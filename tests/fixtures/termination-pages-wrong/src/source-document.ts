document.addEventListener(
  "load",
  (): void => {
    add();
  },
  true,
);
export function add(): void {
  const frame = document.createElement("iframe");
  document.body.append(frame);
  frame.srcdoc = "a";
}
