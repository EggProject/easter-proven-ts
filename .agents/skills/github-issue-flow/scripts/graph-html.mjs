// Builds the execution graph page from the graph JSON: one column per milestone, one row per round, an arrow from every
// blocker to the issue that waits for it. It only computes: the graph-html command reads the file and writes the page.
const NODE = { width: 138, height: 56, pitch: 148, characters: 19, lines: 3 };
const ROW = { top: 74, pitch: 106 };
const LANE = { left: 56, padding: 10, gap: 4, headerLines: 3 };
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

const isText = value => typeof value === 'string' && value.trim() !== '';
const isIdentifier = value => (Number.isInteger(value) && value > 0) || isText(value);
const escapeHtml = text => String(text).replace(/[&<>"']/g, character => `&#${character.charCodeAt(0)};`);
const nameOf = id => (typeof id === 'number' ? `#${id}` : id);
const roundToTenth = value => Math.round(value * 10) / 10;
const byId = (left, right) => (typeof left.id === 'number' && typeof right.id === 'number' ? left.id - right.id : 0);

export function wrap(text, characters) {
  const lines = [];
  for (const word of text.trim().split(/\s+/)) {
    const last = lines.at(-1);
    if (last !== undefined && last.length + 1 + word.length <= characters) lines[lines.length - 1] = `${last} ${word}`;
    else lines.push(word);
  }
  return lines;
}

export const fitsBox = label => {
  const lines = wrap(label, NODE.characters);
  return label.trim() !== '' && lines.length <= NODE.lines && lines.every(line => line.length <= NODE.characters);
};

function linkNodes(issues) {
  const nodes = new Map(issues.map(issue => [String(issue.id), { ...issue, round: 0 }]));
  for (const node of nodes.values()) node.blockers = [...new Set(node.blockedBy.map(String))].map(id => nodes.get(id)).filter(Boolean);
  return nodes;
}

// Gives back the issues by id, each with its blockers and its round.
function readNodes(data) {
  const { repo, title, date, milestones, issues } = data ?? {};
  const problems = [];
  if (!Array.isArray(issues) || !issues.length) problems.push('a JSON issues listája hiányzik vagy üres');
  if (!isText(title)) problems.push('hiányzik a title');
  if (repo != null && typeof repo !== 'string') problems.push('a repo nem szöveg');
  // Date.parse turns February 30 into March 2, so the parsed day has to read back the same.
  const day = isText(date) ? Date.parse(date) : NaN;
  if (Number.isNaN(day) || new Date(day).toISOString().slice(0, 10) !== date) problems.push('a date alakja ÉÉÉÉ-HH-NN, létező nap');
  const ids = new Set();
  const readIssues = (Array.isArray(issues) ? issues : []).map((issue, index) => {
    const { id, title, label, url, milestone, blockedBy } = issue ?? {};
    const who = isIdentifier(id) ? nameOf(id) : `a(z) ${index + 1}. issue`;
    if (!isIdentifier(id)) problems.push(`${who} id-je nem issue-szám és nem szöveg`);
    // The page keeps ids as text, so 5 and "5" would be the same box.
    else if (ids.has(String(id))) problems.push(`${who}: az id kétszer szerepel`);
    else ids.add(String(id));
    if (!isText(title)) problems.push(`${who}: hiányzik a title`);
    if (!isText(label)) problems.push(`${who}: hiányzik a label (rövid felirat)`);
    else if (!fitsBox(label)) problems.push(`${who}: a label nem fér el ${NODE.lines} sorban, soronként ${NODE.characters} karakterrel: ${label}`);
    if (url !== undefined && !(isText(url) && /^https:\/\//.test(url))) problems.push(`${who}: az url nem https:// kezdetű`);
    if (milestone != null && !isText(milestone)) problems.push(`${who}: a milestone név vagy null`);
    if (!Array.isArray(blockedBy)) problems.push(`${who}: a blockedBy nem lista`);
    else if (!blockedBy.every(isIdentifier)) problems.push(`${who}: a blockedBy egyik eleme nem issue-szám és nem szöveg`);
    return { ...issue, who, blockedBy: Array.isArray(blockedBy) ? blockedBy.filter(isIdentifier) : [] };
  });
  for (const { who, blockedBy } of readIssues) {
    for (const blocker of blockedBy) if (!ids.has(String(blocker))) problems.push(`${who}: ismeretlen blokkoló: ${nameOf(blocker)}`);
  }
  if (milestones !== undefined && !(Array.isArray(milestones) && milestones.every(isText))) problems.push('a milestones nem nevek listája');
  const nodes = linkNodes(readIssues.filter(issue => isIdentifier(issue.id)));
  problems.push(...setRounds(nodes));
  if (problems.length) throw new GraphError(problems.join('\n'));
  return [...nodes.values()];
}

// The round of an issue is one more than the latest round among its blockers. Gives back a message for each cycle that
// shares no issue with another one; of the cycles with a shared issue at least one gets a message.
function setRounds(nodes) {
  const cycles = [];
  let left = [...nodes.values()];
  while (left.length) {
    const ready = left.filter(node => node.blockers.every(blocker => blocker.round));
    if (!ready.length) {
      // Walking back along waiting blockers from any waiting issue must run into the cycle.
      const path = [left[0]];
      let start = -1;
      while (start < 0) {
        const next = path.at(-1).blockers.find(blocker => !blocker.round);
        start = path.indexOf(next);
        path.push(next);
      }
      const cycle = path.slice(start);
      cycles.push(`körkörös függőség: ${cycle.map(node => nameOf(node.id)).join(' vár rá: ')}`);
      // A round for its members lets the walk go on to the other cycles.
      for (const node of cycle) node.round = 1;
      left = left.filter(node => !node.round);
      continue;
    }
    for (const node of ready) node.nextRound = 1 + Math.max(0, ...node.blockers.map(blocker => blocker.round));
    for (const node of ready) node.round = node.nextRound;
    left = left.filter(node => !node.round);
  }
  return cycles;
}

// The columns follow the work: the milestone that starts first stands first, then the one whose rounds are earlier on average.
function lanesByWork(nodes) {
  const lanes = new Map();
  for (const node of nodes) {
    const key = node.milestone ?? null;
    if (!lanes.has(key)) lanes.set(key, { name: key ?? NO_MILESTONE, last: key === null, nodes: [] });
    lanes.get(key).nodes.push(node);
  }
  const first = lane => Math.min(...lane.nodes.map(node => node.round));
  const mean = lane => lane.nodes.reduce((sum, node) => sum + node.round, 0) / lane.nodes.length;
  return [...lanes.values()].sort((left, right) => left.last - right.last || first(left) - first(right) || mean(left) - mean(right));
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
  const sorted = lanes.sort((left, right) => place(left) - place(right));
  let x = LANE.left;
  for (const lane of sorted) {
    const index = place(lane);
    const rows = Map.groupBy([...lane.nodes].sort(byId), node => node.round);
    lane.index = index;
    lane.x = x;
    lane.columns = Math.max(...[...rows.values()].map(row => row.length));
    lane.width = lane.columns * NODE.pitch + LANE.padding;
    const characters = Math.floor(lane.width / 8.2);
    lane.header = wrap(lane.name.replace(new RegExp(`\\S{${characters}}(?=\\S)`, 'gu'), '$& '), characters);
    for (const row of rows.values()) row.forEach((node, position) => Object.assign(node, { lane: index, x: lane.x + lane.width / 2 + (position - (row.length - 1) / 2) * NODE.pitch }));
    x += lane.width + LANE.gap;
  }
  return sorted;
}

// An arrow is implied when its target is also reached through another issue; it shows only while highlighted.
function readEdges(nodes) {
  // The later arrows give way to the earlier ones, so this order is part of the drawing.
  const edges = [...nodes].reverse().flatMap(node => [...node.blockers].reverse().map(blocker => ({ from: blocker, to: node })));
  const after = new Map();
  for (const node of [...nodes].sort((left, right) => right.round - left.round)) {
    after.set(node, new Set(edges.filter(edge => edge.from === node).flatMap(edge => [edge.to, ...after.get(edge.to)])));
  }
  for (const edge of edges) edge.implied = edges.some(other => other.from === edge.from && other.to !== edge.to && after.get(other.to).has(edge.to));
  return [...edges.filter(edge => !edge.implied), ...edges.filter(edge => edge.implied)];
}

// Spreads the arrow ends along the side of a box in the order of the boxes at their other end, the nearer round first.
function setPorts(edges, end, other, port) {
  for (const group of Map.groupBy(edges, edge => edge[end]).values()) {
    const step = Math.min(16, (NODE.width - 18) / group.length);
    const distance = edge => Math.abs(edge[other].round - edge[end].round);
    group.sort((left, right) => left[other].x - right[other].x || distance(left) - distance(right)).forEach((edge, position) => {
      edge[port] = edge[end].x + (position - (group.length - 1) / 2) * step;
    });
  }
}

// The places where an arrow may pass a row: every fourth pixel outside the boxes, counted from the box before.
function freePlaces(row, width) {
  const places = [];
  let from = LANE.left + 2;
  for (const x of [...row.map(node => node.x).sort((left, right) => left - right), width + NODE.width / 2]) {
    for (let candidate = from; candidate <= x - NODE.width / 2 - 6; candidate += 4) places.push(candidate);
    from = x + NODE.width / 2 + 6;
  }
  return places;
}

function setPaths(nodes, edges, top, width) {
  const rows = Map.groupBy(nodes, node => node.round);
  const taken = new Map();
  for (const drawn of [edges.filter(edge => !edge.implied), edges.filter(edge => edge.implied)]) {
    setPorts(drawn, 'from', 'to', 'startX');
    setPorts(drawn, 'to', 'from', 'endX');
  }
  for (const edge of edges) {
    let x = edge.startX;
    let y = top(edge.from.round) + NODE.height;
    edge.path = `M${roundToTenth(x)} ${y}`;
    for (let round = edge.from.round + 1; round < edge.to.round; round++) {
      // The arrow passes a row beside the boxes, as near the straight line as the boxes and the earlier arrows let it.
      const ideal = x + (edge.endX - x) / (edge.to.round - round + 1);
      const used = taken.get(round) ?? taken.set(round, []).get(round);
      let free = freePlaces(rows.get(round), width).filter(candidate => used.every(place => Math.abs(place - candidate) >= 8));
      if (!free.length) {
        // Only a full row lets an arrow squeeze between two neighbouring boxes, and only without any place left do two arrows share one.
        const all = Array.from({ length: width - 9 - LANE.left }, (_, offset) => LANE.left + 2 + offset).filter(candidate => rows.get(round).every(node => Math.abs(node.x - candidate) >= NODE.width / 2 + 5));
        const gap = [8, 4, 2, 0].find(distance => all.some(candidate => used.every(place => Math.abs(place - candidate) >= distance)));
        free = all.filter(candidate => used.every(place => Math.abs(place - candidate) >= gap));
      }
      const next = free.reduce((best, candidate) => (Math.abs(candidate - ideal) < Math.abs(best - ideal) ? candidate : best));
      used.push(next);
      edge.path += `C${roundToTenth(x)} ${y + 30} ${next} ${top(round) - 30} ${next} ${top(round)}V${top(round) + NODE.height}`;
      x = next;
      y = top(round) + NODE.height;
    }
    edge.path += `C${roundToTenth(x)} ${y + 30} ${roundToTenth(edge.endX)} ${top(edge.to.round) - 30} ${roundToTenth(edge.endX)} ${top(edge.to.round) - 2}`;
  }
}

function laneColors(count) {
  const colors = [...COLORS];
  // Turning the hue by the golden angle never repeats it; a hue near the four of the fixed colors is skipped.
  for (let turn = 0; colors.length < count; turn++) {
    const hue = (300 + turn * GOLDEN_ANGLE) % 360;
    if ([33, 85, 145, 255].some(fixedHue => Math.abs(fixedHue - hue) < 15)) continue;
    colors.push([`oklch(.92 .045 ${hue})`, `oklch(.5 .12 ${hue})`, `oklch(.34 .06 ${hue})`, `oklch(.76 .11 ${hue})`]);
  }
  return colors.slice(0, count);
}

const textLines = (lines, x, lineHeight) => lines.map((line, index) => `<tspan x="${x}" dy="${index ? lineHeight : 0}">${escapeHtml(line)}</tspan>`).join('');

function style(colors) {
  const variables = offset => colors.map((color, index) => `--c${index}:${color[offset]};--b${index}:${color[offset + 1]}`).join(';');
  const dark = `--bg:#17191d;--ink:#eceef2;--soft:#a3a9b5;--line:#717885;--hot:#ff9a5c;${variables(2)}`;
  return `:root{--bg:#fbfaf7;--ink:#22252b;--soft:#646a75;--line:#8a909c;--hot:#c2410c;${variables(0)}}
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
${colors.map((_, index) => `.k${index} rect{fill:var(--c${index});stroke:var(--b${index})}.m${index}{fill:var(--b${index})}`).join('')}
.on .e{opacity:.15}.on .n{opacity:.28}.on .n.h{opacity:1}.on .e.h{display:inline;stroke:var(--hot);opacity:1;stroke-opacity:1;stroke-width:2}`;
}

// Runs in the page: the box under the pointer lights up with everything it waits for and everything that waits for it.
const PAGE_SCRIPT = `const drawing=document.getElementById("g"),arrows=[...drawing.querySelectorAll(".e")],boxes=[...drawing.querySelectorAll(".n")];
const walk=(id,from,to)=>{const reached=new Set([id]);for(const current of reached)for(const arrow of arrows)if(arrow.dataset[from]===current)reached.add(arrow.dataset[to]);return reached};
const show=id=>{const on=id!==undefined,up=on?walk(id,"n","b"):new Set,down=on?walk(id,"b","n"):new Set;drawing.classList.toggle("on",on);arrows.forEach(arrow=>arrow.classList.toggle("h",up.has(arrow.dataset.n)||down.has(arrow.dataset.b)));boxes.forEach(box=>box.classList.toggle("h",up.has(box.dataset.n)||down.has(box.dataset.n)))};
let over,focused;const mark=()=>show(over??focused);
boxes.forEach(box=>{const id=box.dataset.n;box.addEventListener("pointerenter",()=>{over=id;mark()});box.addEventListener("pointerleave",()=>{over=undefined;mark()});box.addEventListener("focus",()=>{focused=id;mark()});box.addEventListener("blur",()=>{focused=undefined;mark()})});`;

export function graphHtml(data) {
  const nodes = readNodes(data);
  const lanes = setLanes(nodes, data.milestones);
  const edges = readEdges(nodes);
  const rounds = Math.max(...nodes.map(node => node.round));
  const width = lanes.at(-1).x + lanes.at(-1).width + 6;
  // A milestone name longer than three lines pushes the rows down.
  const shift = 16 * Math.max(0, ...lanes.map(lane => lane.header.length - LANE.headerLines));
  const top = round => ROW.top + shift + (round - 1) * ROW.pitch;
  const height = top(rounds + 1);
  setPaths(nodes, edges, top, width);

  const implied = edges.filter(edge => edge.implied).length;
  const date = new Date(data.date).toLocaleDateString('hu-HU', { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' });
  const counts = [`${nodes.length} issue, ${rounds} kör, ${edges.length} függőség`, implied && `a már más úton is következő ${implied} nyíl csak kiemeléskor látszik`].filter(Boolean).join('; ');
  const svg = [
    ...lanes.map(lane => {
      const x = lane.x + lane.width / 2;
      return `<rect class="lane" x="${lane.x}" y="8" width="${lane.width}" height="${height - 16}" rx="10"/><text class="mil m${lane.index}" x="${x}" y="${lane.header.length > 1 || lane.columns < 3 ? 26 : 34}" text-anchor="middle">${textLines(lane.header, x, 16)}</text>`;
    }),
    ...Array.from({ length: rounds }, (_, index) => `<text class="w" x="8" y="${top(index + 1) + 32}">${index + 1}. kör</text>`),
    ...edges.map(edge => `<path class="e${edge.implied ? ' i' : ''}" data-b="${escapeHtml(edge.from.id)}" data-n="${escapeHtml(edge.to.id)}" d="${edge.path}" marker-end="url(#a)"/>`),
    ...nodes.map(node => {
      const lines = wrap(node.label, NODE.characters);
      const y = top(node.round);
      const title = typeof node.id === 'number' ? `#${node.id} ${node.title}` : node.title;
      const body = `<title>${escapeHtml(title)}</title><rect x="${node.x - NODE.width / 2}" y="${y}" width="${NODE.width}" height="${NODE.height}" rx="7"/><text x="${node.x}" y="${y + 32.5 - 7.5 * (lines.length - 1)}" text-anchor="middle">${textLines(lines, node.x, 15)}</text>`;
      const attributes = `class="n k${node.lane}" data-n="${escapeHtml(node.id)}"`;
      return node.url ? `<a href="${escapeHtml(node.url)}" target="_blank" rel="noopener" ${attributes}>${body}</a>` : `<g tabindex="0" ${attributes}>${body}</g>`;
    }),
  ].join('\n');
  return `<!DOCTYPE html>
<html lang="hu"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeHtml(data.repo ? `${data.repo} ${data.title.toLowerCase()}` : data.title)}</title>
<style>
${style(laneColors(lanes.at(-1).index + 1))}
</style></head><body>
<header><h1>${escapeHtml(data.title)}</h1>
<p>Fentről lefelé halad a munka. Az egy körben álló issue-k egyszerre futhatnak, a nyíl arra mutat, ami az előzőre vár. Az oszlopok a milestone-ok.</p>
<p>Ha egy dobozra állsz, kiemelve látod, mire vár és mi vár rá.${nodes.some(node => node.url) ? ' Kattintásra megnyílik az issue a GitHubon.' : ''} ${counts}. Állapot: ${date}</p></header>
<div class="box"><svg id="g" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}" role="group" aria-label="${escapeHtml(data.title)}">
<defs><marker id="a" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L8 4L0 8z"/></marker></defs>
${svg}
</svg></div>
<script>
${PAGE_SCRIPT}
</script></body></html>
`;
}
