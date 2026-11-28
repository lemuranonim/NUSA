"use client";

import { ArrowRight, BookOpen, Clock3, Coins, Sprout } from "lucide-react";
import Link from "./localized-link";
import { useNusa } from "./nusa-provider";
import { playerGuides } from "../lib/player-guide";
import styles from "./player-guide.module.css";

export function PlayerGuide({ locale }: { locale?: "id" | "en" }) {
  const n = useNusa();
  const language = locale ?? n.locale;
  const g = playerGuides[language];
  const en = language === "en";
  return (
    <main className={styles.guide}>
      <section className={styles.hero}>
        <div className={styles.heroCopy}>
          <span className={styles.eyebrow}><BookOpen size={15} aria-hidden="true" />{g.label}</span>
          <h1>{g.title}</h1>
          <p>{g.intro}</p>
          <div className={styles.actions}>
            <Link className={styles.primary} href="/account">{g.startLabel}<ArrowRight size={16} aria-hidden="true" /></Link>
            <Link href="/world">{g.worldLabel}<ArrowRight size={15} aria-hidden="true" /></Link>
          </div>
        </div>
        <div className={styles.heroAside}>
          <Sprout size={42} strokeWidth={1.3} aria-hidden="true" />
          <strong>{en ? "One character. Your own path." : "Satu karakter. Jalan pilihanmu."}</strong>
          <span><Clock3 size={15} aria-hidden="true" />{en ? "Real time · saved progress" : "Waktu nyata · progres tersimpan"}</span>
        </div>
      </section>

      <nav className={styles.contents} aria-label={en ? "Guide contents" : "Isi panduan"}>
        {[["mulai", en ? "Start here" : "Mulai di sini"], ["energi", en ? "Energy & time" : "Energi & waktu"], ["usaha", en ? "Business" : "Usaha"], ["komunitas", en ? "Community" : "Komunitas"], ["faq", en ? "Questions" : "Pertanyaan"]].map(([id, label]) => <a key={id} href={`#${id}`}>{label}</a>)}
      </nav>

      <section className={styles.loop} aria-labelledby="guide-loop-heading">
        <h2 id="guide-loop-heading">{g.loopTitle}</h2>
        <ol>{g.loop.map((step, index) => <li key={step}><span>{String(index + 1).padStart(2, "0")}</span><strong>{step}</strong>{index < g.loop.length - 1 && <ArrowRight size={16} aria-hidden="true" />}</li>)}</ol>
        <p>{g.loopNote}</p>
      </section>

      <section id="mulai" className={styles.section} aria-labelledby="guide-quick-heading">
        <div className={styles.heading}><span className={styles.eyebrow}>{en ? "YOUR FIRST SESSION" : "SESI PERTAMAMU"}</span><h2 id="guide-quick-heading">{g.quickTitle}</h2><p>{g.quickIntro}</p></div>
        <div className={styles.quickGrid}>{g.quickSteps.map((step, index) => <article key={step.title} className={styles.quickCard}>
          <span className={styles.step}>{index + 1}</span><h3>{step.title}</h3><p>{step.body}</p><Link href={step.href}>{step.label}<ArrowRight size={15} aria-hidden="true" /></Link>
        </article>)}</div>
      </section>

      <section className={styles.section} aria-labelledby="guide-chapters-heading">
        <div className={styles.heading}><span className={styles.eyebrow}>{en ? "YOUR LIFE IN NUSA" : "KEHIDUPANMU DI NUSA"}</span><h2 id="guide-chapters-heading">{g.chapterTitle}</h2></div>
        <div className={styles.chapters}>{g.chapters.map((chapter, index) => <article key={chapter.id} id={chapter.id} className={styles.chapter}>
          <div className={styles.chapterTitle}><span>{String(index + 1).padStart(2, "0")}</span><h3>{chapter.title}</h3></div>
          <p>{chapter.intro}</p><ul>{chapter.bullets.map(item => <li key={item}>{item}</li>)}</ul>
          {chapter.example && <p className={styles.example}><Coins size={17} aria-hidden="true" />{chapter.example}</p>}
          <Link className={styles.chapterLink} href={chapter.href}>{chapter.label}<ArrowRight size={15} aria-hidden="true" /></Link>
        </article>)}</div>
      </section>

      <section id="aktivitas" className={styles.section} aria-labelledby="guide-activity-heading">
        <div className={styles.heading}><h2 id="guide-activity-heading">{g.activityTitle}</h2><p>{g.activityIntro}</p></div>
        <div className={styles.tableWrap} role="region" aria-label={g.activityTitle} tabIndex={0}>
          <table><caption className={styles.srOnly}>{g.activityTitle}</caption><thead><tr>{g.activityHeaders.map(h => <th scope="col" key={h}>{h}</th>)}</tr></thead><tbody>{g.activities.map(row => <tr key={row[0]}>{row.map((cell, i) => i === 0 ? <th scope="row" key={i}>{cell}</th> : <td key={i}>{cell}</td>)}</tr>)}</tbody></table>
        </div>
      </section>

      <section id="faq" className={styles.section} aria-labelledby="guide-faq-heading">
        <div className={styles.heading}><span className={styles.eyebrow}>{en ? "FIND YOUR NEXT STEP" : "TEMUKAN LANGKAH BERIKUTNYA"}</span><h2 id="guide-faq-heading">{g.faqTitle}</h2></div>
        <div className={styles.faq}>{g.faqs.map(faq => <details key={faq.question}><summary>{faq.question}</summary><p>{faq.answer}</p></details>)}</div>
      </section>

      <section className={styles.section} aria-labelledby="guide-glossary-heading">
        <div className={styles.heading}><h2 id="guide-glossary-heading">{g.glossaryTitle}</h2></div>
        <dl className={styles.glossary}>{g.glossary.map(item => <div key={item.term}><dt>{item.term}</dt><dd>{item.meaning}</dd></div>)}</dl>
      </section>
      <p className={styles.note}>{g.note}</p>
    </main>
  );
}
