import { writeFile } from "node:fs/promises";
import { playerGuides } from "../apps/web/lib/player-guide.ts";

// The website and downloadable text guide use exactly the same player copy.
for (const [locale, guide] of Object.entries(playerGuides)) {
  const link = href => `https://nusa-staging.vercel.app/${locale}${href === "/" ? "" : href}`;
  const lines = [
    `# ${locale === "id" ? "Panduan Pemain NUSA" : "NUSA Player Guide"} — Alpha v0.6`,
    "", guide.intro, "", `> ${guide.note}`, "",
    `## ${guide.loopTitle}`, "", guide.loop.join(" → "), "", guide.loopNote, "",
    `## ${guide.quickTitle}`, "", guide.quickIntro, "",
  ];
  guide.quickSteps.forEach((step, i) => lines.push(`### ${i + 1}. ${step.title}`, "", step.body, "", `[${step.label}](${link(step.href)})`, ""));
  for (const chapter of guide.chapters) {
    lines.push(`## ${chapter.title}`, "", chapter.intro, "", ...chapter.bullets.map(item => `- ${item}`), "");
    if (chapter.example) lines.push(`> ${chapter.example}`, "");
    lines.push(`[${chapter.label}](${link(chapter.href)})`, "");
  }
  lines.push(`## ${guide.activityTitle}`, "", guide.activityIntro, "",
    `| ${guide.activityHeaders.join(" | ")} |`, `| ${guide.activityHeaders.map(() => "---").join(" | ")} |`,
    ...guide.activities.map(row => `| ${row.join(" | ")} |`), "", `## ${guide.faqTitle}`, "");
  for (const faq of guide.faqs) lines.push(`### ${faq.question}`, "", faq.answer, "");
  lines.push(`## ${guide.glossaryTitle}`, "");
  for (const item of guide.glossary) lines.push(`- **${item.term}:** ${item.meaning}`);
  lines.push("");
  await writeFile(new URL(`../docs/PLAYER_GUIDE_${locale.toUpperCase()}.md`, import.meta.url), lines.join("\n"));
}
console.log("Generated Indonesian and English player guides from shared website copy.");
