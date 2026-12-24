// Builds the execution graph page from the graph JSON: one column per milestone, one row per round, an arrow from every
// blocker to the issue that waits for it. It only computes: the graph-html command reads the file and writes the page.
const NODE = { w: 138, h: 56, pitch: 148, chars: 19, lines: 3 };
const ROW = { top: 74, pitch: 106 };
const LANE = { left: 56, pad: 10, gap: 4, headerLines: 3 };
const NO_MILESTONE = 'Nincs milestone';
// The background and border of the first five columns, light then dark; later columns get a computed hue.
const COLORS = [
  ['#e3e6eb', '#6b7280', '#343a44', '#9aa2b0'],
  ['#fbdcd5', '#b4432b', '#54291f', '#ec8a73'],
  ['#d9e8fb', '#2f66ad', '#1f3b5e', '#82b2ee'],
  ['#dcefdc', '#3a7d3f', '#234527', '#86c78a'],
  ['#f5e6bd', '#94700f', '#4d3f13', '#dbb850'],
];
const GOLDEN_ANGLE = 137.508;

export class GraphError extends Error {}

const esc = text => String(text).replace(/[&<>"']/g, c => `&#${c.charCodeAt(0)};`);
const name = id => (typeof id === 'number' ? `#${id}` : id);
const round = n => Math.round(n * 10) / 10;
const byId = (a, b) => (typeof a.id === 'number' && typeof b.id === 'number' ? a.id - b.id : 0);

export function wrap(text, chars) {
  const lines = [];
  for (const word of text.trim().split(/\s+/)) {
    const last = lines.at(-1);
    if (last !== undefined && last.length + 1 + word.length <= chars) lines[lines.length - 1] = `${last} ${word}`;
    else lines.push(word);
  }
  return lines;
}

export const fitsBox = label => {
  const lines = wrap(label, NODE.chars);
  return label.trim() !== '' && lines.length <= NODE.lines && lines.every(l => l.length <= NODE.chars);
};

function linkNodes(issues) {
  const nodes = new Map(issues.map(issue => [String(issue.id), { ...issue, round: 0 }]));
  for (const n of nodes.values()) n.blockers = [...new Set(Array.isArray(n.blockedBy) ? n.blockedBy.map(String) : [])].map(id => nodes.get(id)).filter(Boolean);
  return nodes;
}

// Gives back the issues by id, each with its blockers and its round.
function readNodes(data) {
  const problems = [];
  const isText = value => typeof value === 'string' && value.trim() !== '';
  if (!data || typeof data !== 'object' || !Array.isArray(data.issues) || !data.issues.length) throw new GraphError('a JSON issues listája hiányzik vagy üres');
  if (!isText(data.title)) problems.push('hiányzik a title');
  // Date.parse turns February 30 into March 2, so the parsed day has to read back the same.
  const day = Date.parse(data.date);
  if (Number.isNaN(day) || new Date(day).toISOString().slice(0, 10) !== data.date) problems.push('a date alakja ÉÉÉÉ-HH-NN, létező nap');
  const ids = new Set();
  data.issues.forEach((issue, i) => {
    if (!issue || typeof issue !== 'object' || !((Number.isInteger(issue.id) && issue.id > 0) || isText(issue.id))) {
      problems.push(`a(z) ${i + 1}. issue id-je nem issue-szám és nem szöveg`);
      return;
    }
    const who = name(issue.id);
    // The page keeps ids as text, so 5 and "5" would be the same box.
    if (ids.has(String(issue.id))) problems.push(`${who}: az id kétszer szerepel`);
    ids.add(String(issue.id));
    if (!isText(issue.title)) problems.push(`${who}: hiányzik a title`);
    if (!isText(issue.label)) problems.push(`${who}: hiányzik a label (rövid felirat)`);
    else if (!fitsBox(issue.label)) problems.push(`${who}: a label nem fér el ${NODE.lines} sorban, soronként ${NODE.chars} karakterrel: ${issue.label}`);
    if (issue.url !== undefined && !/^https:\/\//.test(issue.url)) problems.push(`${who}: az url nem https:// kezdetű`);
    if (issue.milestone != null && !isText(issue.milestone)) problems.push(`${who}: a milestone név vagy null`);
    if (!Array.isArray(issue.blockedBy)) problems.push(`${who}: a blockedBy nem lista`);
  });
  for (const issue of data.issues) {
    if (!Array.isArray(issue?.blockedBy)) continue;
    for (const b of issue.blockedBy) if (!ids.has(String(b))) problems.push(`${name(issue.id)}: ismeretlen blokkoló: ${name(b)}`);
  }
  if (data.milestones !== undefined && !(Array.isArray(data.milestones) && data.milestones.every(isText))) problems.push('a milestones nem nevek listája');
  const nodes = linkNodes(data.issues.filter(issue => issue?.id));
  problems.push(...setRounds(nodes));
  if (problems.length) throw new GraphError(problems.join('\n'));
  return [...nodes.values()];
}

// The round of an issue is one more than the latest round among its blockers. Gives back a message for each cycle.
function setRounds(nodes) {
  const cycles = [];
  let left = [...nodes.values()];
  while (left.length) {
    const ready = left.filter(n => n.blockers.every(b => b.round));
    if (!ready.length) {
      // Walking back along waiting blockers from any waiting issue must run into the cycle.
      const path = [left[0]];
      let at = -1;
      while (at < 0) {
        const next = path.at(-1).blockers.find(b => !b.round);
        at = path.indexOf(next);
        path.push(next);
      }
      const cycle = path.slice(at);
      cycles.push(`körkörös függőség: ${cycle.map(n => name(n.id)).join(' vár rá: ')}`);
      // A round for its members lets the walk go on to the other cycles.
      for (const n of cycle) n.round = 1;
      left = left.filter(n => !n.round);
      continue;
    }
    for (const n of ready) n.nextRound = 1 + Math.max(0, ...n.blockers.map(b => b.round));
    for (const n of ready) n.round = n.nextRound;
    left = left.filter(n => !n.round);
  }
  return cycles;
}

// The columns follow the work: the milestone that starts first stands first, then the one whose rounds are earlier on average.
function lanesByWork(nodes) {
  const lanes = new Map();
  for (const n of nodes) {
    const key = n.milestone ?? null;
    if (!lanes.has(key)) lanes.set(key, { name: key ?? NO_MILESTONE, last: key === null, nodes: [] });
    lanes.get(key).nodes.push(n);
  }
  const first = lane => Math.min(...lane.nodes.map(n => n.round));
  const mean = lane => lane.nodes.reduce((sum, n) => sum + n.round, 0) / lane.nodes.length;
  return [...lanes.values()].sort((a, b) => a.last - b.last || first(a) - first(b) || mean(a) - mean(b));
}

// The order of the milestones over all issues, the closed ones too, so a finished issue changes neither the order nor the color of the columns.
export function milestoneOrder(issues) {
  const nodes = linkNodes(issues);
  setRounds(nodes);
  return lanesByWork([...nodes.values()]).filter(lane => !lane.last).map(lane => lane.name);
}

function setLanes(nodes, given = []) {
  const lanes = lanesByWork(nodes);
  const order = [...new Set([...given, ...lanes.filter(lane => !lane.last).map(lane => lane.name)])];
  const place = lane => (lane.last ? order.length : order.indexOf(lane.name));
  const sorted = lanes.sort((a, b) => place(a) - place(b));
  let x = LANE.left;
  for (const lane of sorted) {
    const index = place(lane);
    const rows = Map.groupBy([...lane.nodes].sort(byId), n => n.round);
    lane.index = index;
    lane.x = x;
    lane.cols = Math.max(...[...rows.values()].map(r => r.length));
    lane.w = lane.cols * NODE.pitch + LANE.pad;
    const chars = Math.floor(lane.w / 8.2);
    lane.header = wrap(lane.name.replace(new RegExp(`\\S{${chars}}(?=\\S)`, 'gu'), '$& '), chars);
    for (const row of rows.values()) row.forEach((n, i) => Object.assign(n, { lane: index, x: lane.x + lane.w / 2 + (i - (row.length - 1) / 2) * NODE.pitch }));
    x += lane.w + LANE.gap;
  }
  return sorted;
}

// An arrow is implied when its target is also reached through another issue; it shows only while highlighted.
function readEdges(nodes) {
  // The later arrows give way to the earlier ones, so this order is part of the drawing.
  const edges = [...nodes].reverse().flatMap(n => [...n.blockers].reverse().map(b => ({ from: b, to: n })));
  const after = new Map();
  for (const n of [...nodes].sort((a, b) => b.round - a.round)) {
    after.set(n, new Set(edges.filter(e => e.from === n).flatMap(e => [e.to, ...after.get(e.to)])));
  }
  for (const e of edges) e.implied = edges.some(o => o.from === e.from && o.to !== e.to && after.get(o.to).has(e.to));
  return [...edges.filter(e => !e.implied), ...edges.filter(e => e.implied)];
}

// Spreads the arrow ends along the side of a box in the order of the boxes at their other end, the nearer round first.
function setPorts(edges, end, other, port) {
  for (const group of Map.groupBy(edges, e => e[end]).values()) {
    const step = Math.min(16, (NODE.w - 18) / group.length);
    group.sort((a, b) => a[other].x - b[other].x || Math.abs(a[other].round - a[end].round) - Math.abs(b[other].round - b[end].round)).forEach((e, i) => {
      e[port] = e[end].x + (i - (group.length - 1) / 2) * step;
    });
  }
}

// The places where an arrow may pass a row: every fourth pixel outside the boxes, counted from the box before.
function freePlaces(row, width) {
  const places = [];
  let from = LANE.left + 2;
  for (const x of [...row.map(n => n.x).sort((a, b) => a - b), width + NODE.w / 2]) {
    for (let c = from; c <= x - NODE.w / 2 - 6; c += 4) places.push(c);
    from = x + NODE.w / 2 + 6;
  }
  return places;
}

function setPaths(nodes, edges, top, width) {
  const rows = Map.groupBy(nodes, n => n.round);
  const taken = new Map();
  for (const drawn of [edges.filter(e => !e.implied), edges.filter(e => e.implied)]) {
    setPorts(drawn, 'from', 'to', 'x1');
    setPorts(drawn, 'to', 'from', 'x2');
  }
  for (const e of edges) {
    let x = e.x1;
    let y = top(e.from.round) + NODE.h;
    e.d = `M${round(x)} ${y}`;
    for (let r = e.from.round + 1; r < e.to.round; r++) {
      // The arrow passes a row beside the boxes, as near the straight line as the boxes and the earlier arrows let it.
      const ideal = x + (e.x2 - x) / (e.to.round - r + 1);
      const used = taken.get(r) ?? taken.set(r, []).get(r);
      let free = freePlaces(rows.get(r), width).filter(c => used.every(u => Math.abs(u - c) >= 8));
      if (!free.length) {
        // Only a full row lets an arrow squeeze between two neighbouring boxes, and only without any place left do two arrows share one.
        const all = Array.from({ length: width - 9 - LANE.left }, (_, i) => LANE.left + 2 + i).filter(c => rows.get(r).every(n => Math.abs(n.x - c) >= NODE.w / 2 + 5));
        const gap = [8, 4, 2, 0].find(g => all.some(c => used.every(u => Math.abs(u - c) >= g)));
        free = all.filter(c => used.every(u => Math.abs(u - c) >= gap));
      }
      const next = free.reduce((a, b) => (Math.abs(b - ideal) < Math.abs(a - ideal) ? b : a));
      used.push(next);
      e.d += `C${round(x)} ${y + 30} ${next} ${top(r) - 30} ${next} ${top(r)}V${top(r) + NODE.h}`;
      x = next;
      y = top(r) + NODE.h;
    }
    e.d += `C${round(x)} ${y + 30} ${round(e.x2)} ${top(e.to.round) - 30} ${round(e.x2)} ${top(e.to.round) - 2}`;
  }
}

function laneColors(count) {
  const colors = [...COLORS];
  // Turning the hue by the golden angle never repeats it; a hue near the four of the fixed colors is skipped.
  for (let i = 0; colors.length < count; i++) {
    const hue = (300 + i * GOLDEN_ANGLE) % 360;
    if ([33, 85, 145, 255].some(h => Math.abs(h - hue) < 15)) continue;
    colors.push([`oklch(.92 .045 ${hue})`, `oklch(.5 .12 ${hue})`, `oklch(.34 .06 ${hue})`, `oklch(.76 .11 ${hue})`]);
  }
  return colors.slice(0, count);
}

const tspans = (lines, x, dy) => lines.map((l, i) => `<tspan x="${x}" dy="${i ? dy : 0}">${esc(l)}</tspan>`).join('');

function style(colors) {
  const vars = at => colors.map((c, i) => `--c${i}:${c[at]};--b${i}:${c[at + 1]}`).join(';');
  const dark = `--bg:#17191d;--ink:#eceef2;--soft:#a3a9b5;--line:#717885;--hot:#ff9a5c;${vars(2)}`;
  return `:root{--bg:#fbfaf7;--ink:#22252b;--soft:#646a75;--line:#8a909c;--hot:#c2410c;${vars(0)}}
@media(prefers-color-scheme:dark){:root:not([data-theme=light]){${dark}}}
:root[data-theme=dark]{${dark}}
body{margin:0;background:var(--bg);color:var(--ink);font:15px/1.5 system-ui,sans-serif}
header{padding:20px 24px 4px;max-width:78ch}h1{font-size:22px;margin:0 0 6px}p{margin:0 0 8px;color:var(--soft)}
.box{overflow:auto;padding:8px 16px 24px}svg{display:block;font:500 12.5px system-ui,sans-serif}
.lane{fill:none;stroke:var(--line);stroke-opacity:.35}.mil{font-weight:650;font-size:14px}.w{fill:var(--soft);font-size:13px}
.e{fill:none;stroke:var(--line);stroke-width:1.3;stroke-opacity:.7}.e.i{display:none}
/* A browser without context-stroke keeps the first fill, otherwise its arrowheads would be black, also on the dark background. */
#a path{fill:var(--line);fill:context-stroke}
.n text{fill:var(--ink)}.n rect{stroke-width:1.4}a.n{cursor:pointer}.n:focus-visible{outline:none}.n:focus-visible rect{stroke-width:3.5}
${colors.map((_, i) => `.k${i} rect{fill:var(--c${i});stroke:var(--b${i})}.m${i}{fill:var(--b${i})}`).join('')}
.on .e{opacity:.15}.on .n{opacity:.28}.on .n.h{opacity:1}.on .e.h{display:inline;stroke:var(--hot);opacity:1;stroke-opacity:1;stroke-width:2}`;
}

// Runs in the page: the box under the pointer lights up with everything it waits for and everything that waits for it.
const PAGE_SCRIPT = `const g=document.getElementById("g"),E=[...g.querySelectorAll(".e")],N=[...g.querySelectorAll(".n")];
const walk=(n,from,to)=>{const s=new Set([n]);for(const x of s)for(const e of E)if(e.dataset[from]===x)s.add(e.dataset[to]);return s};
const show=n=>{const on=n!==undefined,up=on?walk(n,"n","b"):new Set,down=on?walk(n,"b","n"):new Set;g.classList.toggle("on",on);E.forEach(e=>e.classList.toggle("h",up.has(e.dataset.n)||down.has(e.dataset.b)));N.forEach(a=>a.classList.toggle("h",up.has(a.dataset.n)||down.has(a.dataset.n)))};
let over,focused;const mark=()=>show(over??focused);
N.forEach(a=>{const n=a.dataset.n;a.addEventListener("pointerenter",()=>{over=n;mark()});a.addEventListener("pointerleave",()=>{over=undefined;mark()});a.addEventListener("focus",()=>{focused=n;mark()});a.addEventListener("blur",()=>{focused=undefined;mark()})});`;

export function graphHtml(data) {
  const nodes = readNodes(data);
  const lanes = setLanes(nodes, data.milestones);
  const edges = readEdges(nodes);
  const rounds = Math.max(...nodes.map(n => n.round));
  const width = lanes.at(-1).x + lanes.at(-1).w + 6;
  // A milestone name longer than three lines pushes the rows down.
  const shift = 16 * Math.max(0, ...lanes.map(l => l.header.length - LANE.headerLines));
  const top = r => ROW.top + shift + (r - 1) * ROW.pitch;
  const height = top(rounds + 1);
  setPaths(nodes, edges, top, width);

  const implied = edges.filter(e => e.implied).length;
  const date = new Date(data.date).toLocaleDateString('hu-HU', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' });
  const counts = [`${nodes.length} issue, ${rounds} kör, ${edges.length} függőség`, implied && `a már más úton is következő ${implied} nyíl csak kiemeléskor látszik`].filter(Boolean).join('; ');
  const svg = [
    ...lanes.map(l => {
      const x = l.x + l.w / 2;
      return `<rect class="lane" x="${l.x}" y="8" width="${l.w}" height="${height - 16}" rx="10"/><text class="mil m${l.index}" x="${x}" y="${l.header.length > 1 || l.cols < 3 ? 26 : 34}" text-anchor="middle">${tspans(l.header, x, 16)}</text>`;
    }),
    ...Array.from({ length: rounds }, (_, i) => `<text class="w" x="8" y="${top(i + 1) + 32}">${i + 1}. kör</text>`),
    ...edges.map(e => `<path class="e${e.implied ? ' i' : ''}" data-b="${esc(e.from.id)}" data-n="${esc(e.to.id)}" d="${e.d}" marker-end="url(#a)"/>`),
    ...nodes.map(n => {
      const lines = wrap(n.label, NODE.chars);
      const y = top(n.round);
      const title = typeof n.id === 'number' ? `#${n.id} ${n.title}` : n.title;
      const body = `<title>${esc(title)}</title><rect x="${n.x - NODE.w / 2}" y="${y}" width="${NODE.w}" height="${NODE.h}" rx="7"/><text x="${n.x}" y="${y + 32.5 - 7.5 * (lines.length - 1)}" text-anchor="middle">${tspans(lines, n.x, 15)}</text>`;
      const attrs = `class="n k${n.lane}" data-n="${esc(n.id)}"`;
      return n.url ? `<a href="${esc(n.url)}" target="_blank" rel="noopener" ${attrs}>${body}</a>` : `<g tabindex="0" ${attrs}>${body}</g>`;
    }),
  ].join('\n');
  return `<!DOCTYPE html>
<html lang="hu"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${esc(data.repo ? `${data.repo} ${data.title.toLowerCase()}` : data.title)}</title>
<style>
${style(laneColors(lanes.at(-1).index + 1))}
</style></head><body>
<header><h1>${esc(data.title)}</h1>
<p>Fentről lefelé halad a munka. Az egy körben álló issue-k egyszerre futhatnak, a nyíl arra mutat, ami az előzőre vár. Az oszlopok a milestone-ok.</p>
<p>Ha egy dobozra állsz, kiemelve látod, mire vár és mi vár rá.${nodes.some(n => n.url) ? ' Kattintásra megnyílik az issue a GitHubon.' : ''} ${counts}. Állapot: ${date}</p></header>
<div class="box"><svg id="g" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}" role="group" aria-label="${esc(data.title)}">
<defs><marker id="a" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L8 4L0 8z"/></marker></defs>
${svg}
</svg></div>
<script>
${PAGE_SCRIPT}
</script></body></html>
`;
}
