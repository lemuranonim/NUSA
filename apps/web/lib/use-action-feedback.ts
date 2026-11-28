"use client";
import { useCallback, useEffect, useState, type RefCallback } from "react";
import { focusActionFeedback } from "./action-feedback.mjs";

export function useActionFeedback(
  message: string | null | undefined,
  revision?: unknown,
): RefCallback<HTMLElement> {
  const [element, setElement] = useState<HTMLElement | null>(null);
  const ref = useCallback((node: HTMLElement | null) => {
    setElement(node);
  }, []);
  useEffect(() => {
    if (!message || !element) return;
    return focusActionFeedback(element);
  }, [message, element, revision]);
  return ref;
}
