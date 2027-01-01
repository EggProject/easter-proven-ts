export function start(images: NodeListOf<HTMLImageElement>): void {
  const observer = new IntersectionObserver((entries: IntersectionObserverEntry[]): void => {
    for (const entry of entries) {
      if (entry.isIntersecting) {
        entry.target.classList.add("seen");
        observer.unobserve(entry.target);
      }
    }
  });
  for (const image of images) {
    observer.observe(image);
  }
}
