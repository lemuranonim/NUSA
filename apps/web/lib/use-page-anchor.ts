"use client";
import { useEffect, useRef } from "react";
export function usePageAnchor(ready: unknown) {
  const handled = useRef("");
  useEffect(() => {
    if (!ready) return;
    const jump = () => {
      let hash: string;
      try {
        hash = decodeURIComponent(window.location.hash.slice(1));
      } catch {
        return;
      }
      if (!hash || handled.current === hash) return;
      const target = document.getElementById(hash);
      if (target) {
        handled.current = hash;
        target.scrollIntoView({ block: "start" });
      }
    };
    const frame = requestAnimationFrame(jump);
    window.addEventListener("hashchange", jump);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("hashchange", jump);
    };
  }, [ready]);
}
