// Builds the portal presentation from presentation/slides.mjs:
//   static/files/<deck.file>        the PowerPoint, with speaker notes
//   ../docs/overview/presentation.md the same slides as a docs page
// Run `npm run presentation` from documentation/. `--check` only verifies the
// docs page matches the slides (the .pptx is binary and not compared).

import {mkdirSync, readFileSync, writeFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import PptxGenJS from 'pptxgenjs';

import {deck, slides} from '../presentation/slides.mjs';

const documentationRoot = fileURLToPath(new URL('../', import.meta.url));
const pagePath = `${documentationRoot}../docs/overview/presentation.md`;
const filesDir = `${documentationRoot}static/files/`;

const color = {
  navy900: '0C1220',
  navy800: '121826',
  gold: 'F5C518',
  amber: 'B45309',
  page: 'F6F5F2',
  white: 'FFFFFF',
  body: '3F3F46',
  line: 'ECE7DC',
  slate300: 'CBD5E1',
  slate400: '94A3B8',
};
// Arial is on every machine that opens the file; PowerPoint has no font fallback.
const font = {display: 'Arial', body: 'Arial'};

const themes = {
  dark: {bg: color.navy900, title: color.white, text: color.slate300, muted: color.slate400, eyebrow: color.gold, card: color.navy800, tag: color.gold},
  light: {bg: color.page, title: color.navy900, text: color.body, muted: '6B7280', eyebrow: color.amber, card: color.white, tag: color.amber},
  white: {bg: color.white, title: color.navy900, text: color.body, muted: '6B7280', eyebrow: color.amber, card: color.page, tag: color.amber},
};

// 16:9 slide, 13.333 × 7.5 in.
const W = 13.333;
const M = 0.7;
const CONTENT_W = W - 2 * M;

function header(slide, s, t) {
  slide.addText(s.eyebrow.toUpperCase(), {
    x: M, y: 0.45, w: CONTENT_W, h: 0.4,
    fontFace: font.display, fontSize: 13, bold: true, color: t.eyebrow, charSpacing: 2,
  });
  slide.addText(s.title, {
    x: M, y: 0.85, w: CONTENT_W, h: 1.1,
    fontFace: font.display, fontSize: 28, bold: true, color: t.title, valign: 'top', fit: 'shrink',
  });
}

function footer(slide, s, t, y = 6.75) {
  if (!s.footer) return;
  slide.addText(s.footer, {
    x: M, y, w: CONTENT_W, h: 0.45, fontFace: font.body, fontSize: 12, color: t.muted, fit: 'shrink',
  });
}

function card(slide, t, {x, y, w, h, tag, title, body, note, accent, number}) {
  slide.addShape('rect', {
    x, y, w, h, fill: {color: t.card},
    line: accent ? {color: color.gold, width: 2.5} : {color: t.card === color.white ? color.line : t.card, width: 1},
  });
  const runs = [];
  if (number !== undefined)
    runs.push({text: `${number}`, options: {fontFace: font.display, fontSize: 28, bold: true, color: color.gold, breakLine: true}});
  if (tag)
    runs.push({text: tag.toUpperCase(), options: {fontFace: font.display, fontSize: 11, bold: true, color: t.tag, breakLine: true, charSpacing: 1}});
  if (title)
    runs.push({text: title, options: {fontFace: font.display, fontSize: 20, bold: true, color: t.title, breakLine: true, paraSpaceBefore: 4}});
  if (body)
    runs.push({text: body, options: {fontFace: font.body, fontSize: 16, color: t.text, breakLine: Boolean(note), paraSpaceBefore: 6}});
  if (note)
    runs.push({text: note, options: {fontFace: font.body, fontSize: 12, color: t.muted, paraSpaceBefore: 10}});
  slide.addText(runs, {x: x + 0.2, y: y + 0.15, w: w - 0.4, h: h - 0.3, valign: 'top', fit: 'shrink'});
}

const render = {
  title(slide, s, t) {
    slide.addShape('rect', {x: 0, y: 0, w: W, h: 0.18, fill: {color: color.gold}, line: {color: color.gold}});
    slide.addText(s.eyebrow.toUpperCase(), {
      x: M, y: 1.6, w: CONTENT_W, h: 0.4, fontFace: font.display, fontSize: 14, bold: true, color: t.eyebrow, charSpacing: 2,
    });
    slide.addText(s.title, {
      x: M, y: 2.1, w: CONTENT_W, h: 1.3, fontFace: font.display, fontSize: 48, bold: true, color: t.title,
    });
    slide.addShape('rect', {x: M, y: 3.55, w: 1.2, h: 0.07, fill: {color: color.gold}, line: {color: color.gold}});
    slide.addText(s.lead, {
      x: M, y: 3.85, w: 9.5, h: 1.3, fontFace: font.body, fontSize: 20, color: t.text, valign: 'top',
    });
    footer(slide, s, t, 6.6);
  },

  cards(slide, s, t) {
    header(slide, s, t);
    const n = s.cards.length;
    const cols = n === 4 ? 2 : n;
    const rows = Math.ceil(n / cols);
    const gap = 0.35;
    const top = 2.2;
    const w = (CONTENT_W - gap * (cols - 1)) / cols;
    // Cards are sized for their text, not stretched to the bottom of the slide.
    const tallest = Math.max(...s.cards.map((c) => (c.title ? 0.5 : 0) + (c.note ? 0.5 : 0) + (c.body.length / (w * 9)) * 0.36));
    const h = Math.min(rows === 1 ? 4.2 : 2.05, Math.max(rows === 1 ? 2.4 : 1.6, 0.9 + tallest + (s.numbered ? 0.5 : 0)));
    s.cards.forEach((c, i) => {
      const col = i % cols;
      const row = Math.floor(i / cols);
      card(slide, t, {...c, number: s.numbered ? i + 1 : undefined, x: M + col * (w + gap), y: top + row * (h + gap), w, h});
    });
    footer(slide, s, t);
  },

  steps(slide, s, t) {
    header(slide, s, t);
    const n = s.steps.length;
    const arrow = 0.45;
    const w = (CONTENT_W - arrow * (n - 1)) / n;
    const y = 2.4;
    const h = 3.0;
    s.steps.forEach((step, i) => {
      const x = M + i * (w + arrow);
      card(slide, t, {...step, number: i + 1, x, y, w, h});
      if (i < n - 1)
        slide.addShape('rightArrow', {
          x: x + w + 0.07, y: y + h / 2 - 0.16, w: arrow - 0.14, h: 0.32, fill: {color: color.amber}, line: {color: color.amber},
        });
    });
    footer(slide, s, t);
  },

  table(slide, s, t) {
    header(slide, s, t);
    const cols = s.table.head.length;
    const firstW = cols === 2 ? 3.4 : 2.8;
    const restW = (CONTENT_W - firstW) / (cols - 1);
    const cell = (text, opts = {}) => ({text, options: {fontFace: font.body, fontSize: 14, color: t.text, valign: 'middle', ...opts}});
    const rows = [
      s.table.head.map((h) => cell(h, {fontFace: font.display, bold: true, color: color.white, fill: {color: color.navy900}})),
      ...s.table.rows.map((r) =>
        r.map((v, i) => cell(v, {bold: i === 0, color: i === 0 ? t.title : t.text, fill: {color: t.card}})),
      ),
    ];
    slide.addTable(rows, {
      x: M, y: 2.2, w: CONTENT_W, colW: [firstW, ...Array(cols - 1).fill(restW)],
      border: {type: 'solid', pt: 1, color: color.line}, margin: 0.1, rowH: 0.55,
    });
    footer(slide, s, t);
  },

  'list-code'(slide, s, t) {
    header(slide, s, t);
    const leftW = 4.6;
    slide.addText(s.lead, {x: M, y: 2.1, w: leftW, h: 1.2, fontFace: font.body, fontSize: 18, color: t.text, valign: 'top'});
    slide.addText(
      s.bullets.map((b) => ({text: b, options: {bullet: {indent: 16}, breakLine: true}})),
      {x: M, y: 3.4, w: leftW, h: 3, fontFace: font.body, fontSize: 16, color: t.text, valign: 'top', paraSpaceAfter: 6},
    );
    const codeX = M + leftW + 0.4;
    slide.addShape('rect', {x: codeX, y: 2.1, w: W - M - codeX, h: 4.7, fill: {color: color.navy900}, line: {color: color.navy900}});
    // Non-breaking spaces keep the YAML indentation, which PowerPoint would trim.
    const code = s.code.replace(/^ +/gm, (spaces) => '\u00a0'.repeat(spaces.length));
    slide.addText(code, {
      x: codeX + 0.2, y: 2.2, w: W - M - codeX - 0.4, h: 4.5,
      fontFace: 'Courier New', fontSize: 12, color: color.slate300, valign: 'top', fit: 'shrink',
    });
  },

  list(slide, s, t) {
    header(slide, s, t);
    const items = s.bullets.map((b, i) =>
      s.numbered
        ? [
            {text: `${i + 1}   `, options: {bold: true, color: t.eyebrow}},
            {text: b, options: {breakLine: true}},
          ]
        : [{text: b, options: {bullet: {indent: 16}, breakLine: true}}],
    );
    slide.addText(items.flat(), {
      x: M, y: 2.1, w: CONTENT_W, h: 4.3, fontFace: font.body, fontSize: 18, color: t.text, valign: 'top', paraSpaceAfter: 8,
    });
    footer(slide, s, t);
  },
};

function buildPptx(fileName, only = slides) {
  const pptx = new PptxGenJS();
  pptx.layout = 'LAYOUT_WIDE';
  pptx.title = deck.title;
  pptx.company = 'Ministry of Health, Uganda';
  for (const s of only) {
    const t = themes[s.theme];
    const slide = pptx.addSlide();
    slide.background = {color: t.bg};
    render[s.kind](slide, s, t);
    if (s.notes) slide.addNotes(s.notes);
  }
  return pptx.writeFile({fileName});
}

// Markdown text outside code: escape < so `<id>` is not read as HTML.
const md = (text) => text.replace(/</g, '&lt;');
const cellText = (text) => md(text).replace(/\|/g, '\\|');

function slideMarkdown(s, index) {
  const lines = [`## ${index + 1}. ${md(s.title)}`, '', `*${md(s.eyebrow)}*`, ''];
  if (s.kind === 'title') lines.push(md(s.lead), '');
  if (s.cards)
    s.cards.forEach((c, i) => {
      const label = [s.numbered ? `${i + 1}.` : null, c.tag, c.title].filter(Boolean).join(' · ');
      lines.push(`- **${md(label)}**: ${md(c.body)}${c.note ? ` *(${md(c.note)})*` : ''}`);
    });
  if (s.steps) s.steps.forEach((st, i) => lines.push(`${i + 1}. **${md(st.title)}**: ${md(st.body)}`));
  if (s.lead && s.kind !== 'title') lines.push(md(s.lead), '');
  if (s.bullets)
    s.bullets.forEach((b, i) => lines.push(`${s.numbered ? `${i + 1}.` : '-'} ${md(b)}`));
  if (s.table) {
    lines.push(`| ${s.table.head.map(cellText).join(' | ')} |`, `| ${s.table.head.map(() => '---').join(' | ')} |`);
    s.table.rows.forEach((r) => lines.push(`| ${r.map(cellText).join(' | ')} |`));
  }
  if (s.code) lines.push('', '```yaml', s.code, '```');
  if (s.footer) lines.push('', md(s.footer));
  if (s.notes) lines.push('', `> **Speaker notes:** ${md(s.notes)}`);
  return lines.join('\n').replace(/\n{3,}/g, '\n\n');
}

function buildPage() {
  return `---
title: Portal presentation
description: Slides introducing the Integrated Health Portal and how a system connects to it.
---

<!-- Generated by documentation/scripts/build-presentation.mjs from documentation/presentation/slides.mjs. Edit the slides file and run \`npm run presentation\` in documentation/. -->

# ${deck.title}

${deck.subtitle}

**[Download the PowerPoint (.pptx)](pathname:///files/${deck.file})** · ${deck.asOf} · ${slides.length} slides with speaker notes

The slides are the short version of the [architecture](./architecture.md) for system owners and developers. Health workers should read the [User SOP](./user-sop.md).

${slides.map(slideMarkdown).join('\n\n')}
`;
}

const page = buildPage();
const previewAt = process.argv.indexOf('--preview');
if (previewAt !== -1) {
  // One file per slide, so a viewer that shows only the first slide (Quick Look)
  // can still preview each one: `npm run presentation -- --preview <dir>`.
  const dir = process.argv[previewAt + 1];
  mkdirSync(dir, {recursive: true});
  for (const [i, s] of slides.entries())
    await buildPptx(`${dir}/${String(i + 1).padStart(2, '0')}-${s.id}.pptx`, [s]);
  console.log(`Wrote ${slides.length} single-slide previews to ${dir}.`);
} else if (process.argv.includes('--check')) {
  const current = readFileSync(pagePath, 'utf8');
  if (current !== page) {
    console.error('docs/overview/presentation.md is out of date: run `npm run presentation` in documentation/.');
    process.exit(1);
  }
  console.log('Presentation page matches presentation/slides.mjs.');
} else {
  writeFileSync(pagePath, page);
  mkdirSync(filesDir, {recursive: true});
  await buildPptx(`${filesDir}${deck.file}`);
  console.log(`Wrote docs/overview/presentation.md and static/files/${deck.file} (${slides.length} slides).`);
}
