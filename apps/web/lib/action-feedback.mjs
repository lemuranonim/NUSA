// Run after the result is committed so focus never remains on a distant trigger.
// Callers opt in with action results; polling and loading notices stay passive.
export function focusActionFeedback(element, environment = window) {
  const frame = environment.requestAnimationFrame(() => {
    if (!element.isConnected) return;
    element.focus({ preventScroll: true });
    const rect = element.getBoundingClientRect();
    const viewport = environment.visualViewport;
    const top = (viewport?.offsetTop ?? 0) + 12;
    const bottom =
      (viewport?.offsetTop ?? 0) +
      (viewport?.height ?? environment.innerHeight) -
      12;
    if (rect.top >= top && rect.bottom <= bottom) return;
    element.scrollIntoView({
      block: rect.height > bottom - top ? "start" : "center",
      inline: "nearest",
      behavior: environment.matchMedia("(prefers-reduced-motion: reduce)")
        .matches
        ? "instant"
        : "smooth",
    });
  });
  return () => environment.cancelAnimationFrame(frame);
}
