"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ComponentProps } from "react";
export default function LocalizedLink(props: ComponentProps<typeof Link>) {
  const path = usePathname(), locale = /^\/(id|en)(?:\/|$)/.exec(path)?.[1];
  let href = props.href;
  if (locale && typeof href === "string" && href.startsWith("/") && !href.startsWith("//") && !/^\/(id|en)(?:\/|$)/.test(href)) href = `/${locale}${href === "/" ? "" : href}`;
  return <Link {...props} href={href} />;
}
