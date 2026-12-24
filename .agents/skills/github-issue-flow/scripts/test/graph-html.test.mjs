import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { fitsBox, graphHtml, GraphError, milestoneOrder, wrap } from '../graph-html.mjs';

const issue = (id, blockedBy = [], extra = {}) => ({ id, title: `Cím ${id}`, label: `Felirat ${id}`, milestone: 'v0.1', blockedBy, ...extra });
const graph = (...issues) => ({ title: 'Végrehajtási gráf', date: '2026-12-23', issues });
const boxes = html => Object.fromEntries([...html.matchAll(/class="n k(\d+)" data-n="([^"]+)"><title>[^<]*<\/title><rect x="([\d.]+)" y="([\d.]+)"/g)].map(m => [m[2], { lane: Number(m[1]), x: Number(m[3]), y: Number(m[4]) }]));
const arrows = html => [...html.matchAll(/class="e( i)?" data-b="([^"]+)" data-n="([^"]+)"/g)].map(m => ({ b: m[2], n: m[3], implied: Boolean(m[1]) }));

// Runs the script of the page on stand-in elements and gives back the boxes and arrows lit up for the pointed box.
function litFor(html, id, ...events) {
  const element = dataset => {
    const classes = new Set();
    const on = {};
    return { dataset, classes, on, classList: { toggle: (c, add) => (add ? classes.add(c) : classes.delete(c)) }, addEventListener: (type, fn) => { on[type] = fn; } };
  };
  const es = arrows(html).map(element);
  const ns = Object.keys(boxes(html)).map(n => element({ n }));
  const g = { ...element({}), querySelectorAll: selector => (selector === '.e' ? es : ns) };
  vm.runInNewContext(html.match(/<script>([\s\S]*?)<\/script>/)[1], { document: { getElementById: () => g } });
  const pointed = ns.find(n => n.dataset.n === id);
  const lit = () => ({ boxes: ns.filter(n => n.classes.has('h')).map(n => n.dataset.n), arrows: es.filter(e => e.classes.has('h')).map(e => `${e.dataset.b}>${e.dataset.n}`).sort(), on: g.classes.has('on') });
  return events.map(type => {
    pointed.on[type]();
    return lit();
  });
}

test('the round of an issue is the longest chain of blockers before it', () => {
  const at = boxes(graphHtml(graph(issue(1), issue(2, [1]), issue(3, [1, 2]), issue(4))));
  assert.deepEqual([1, 2, 3, 4].map(id => (at[id].y - 74) / 106 + 1), [1, 2, 3, 1]);
  const given = boxes(graphHtml(graph(issue(1, [], { round: 99 }), issue(2, [1]))));
  assert.deepEqual([given[1].y, given[2].y], [74, 180], 'a round written in the JSON does not count');
  assert.ok(at[1].x < at[4].x, 'boxes of one round stand side by side, by number');
});

test('an arrow that also follows from other arrows is hidden until it is highlighted', () => {
  const html = graphHtml(graph(issue(1), issue(2, [1]), issue(3, [1, 2])));
  assert.deepEqual(arrows(html), [{ b: '2', n: '3', implied: false }, { b: '1', n: '2', implied: false }, { b: '1', n: '3', implied: true }]);
  assert.match(html, /3 issue, 3 kör, 3 függőség; a már más úton is következő 1 nyíl csak kiemeléskor látszik\. Állapot: 2026\. december 23\.<\/p>/);
});

test('pointing at a box lights up its whole path in both directions, not only its neighbours', () => {
  const html = graphHtml(graph(issue(1), issue(2, [1]), issue(3, [2]), issue(4, [3]), issue(5, [4]), issue(6, [1]), issue(7, [6, 5])));
  const lit = { boxes: ['1', '2', '3', '4', '5', '7'], arrows: ['1>2', '2>3', '3>4', '4>5', '5>7'], on: true };
  const none = { boxes: [], arrows: [], on: false };
  assert.deepEqual(litFor(html, '4', 'pointerenter', 'pointerleave'), [lit, none]);
  assert.deepEqual(litFor(html, '4', 'focus', 'blur'), [lit, none]);
  assert.deepEqual(litFor(html, '4', 'focus', 'pointerenter', 'pointerleave', 'blur'), [lit, lit, lit, none], 'the focused box stays lit when the pointer leaves it');
  assert.deepEqual(litFor(html, '4', 'pointerenter', 'focus', 'blur', 'pointerleave'), [lit, lit, lit, none], 'the pointed box stays lit when it loses the focus');
});

test('the columns follow the first round, and the issues without a milestone stand in their own last column', () => {
  const html = graphHtml(graph(issue(1, [], { milestone: null }), issue(2, [3], { milestone: 'Második' }), issue(3, [], { milestone: 'Első' })));
  const at = boxes(html);
  assert.deepEqual([3, 2, 1].map(id => at[id].lane), [0, 1, 2]);
  assert.match(html, /Nincs milestone/);
});

test('a milestone name longer than its column breaks inside the word', () => {
  const html = graphHtml(graph(issue(1, [], { milestone: 'Megszentségteleníthetetlen kiadás' })));
  const header = html.match(/<text class="mil m0"[^>]*>(.*?)<\/text>/)[1];
  assert.deepEqual([...header.matchAll(/>([^<]+)</g)].map(m => m[1]), ['Megszentségteleníth', 'etetlen kiadás']);
});

test('the page draws the approved sample: boxes, arrows, columns, colors and texts', () => {
  const sample = JSON.parse(readFileSync(new URL('./fixtures/sample-graph.json', import.meta.url), 'utf8'));
  const html = graphHtml(graph(...sample.issues.map(([id, column, blockedBy]) => issue(id, blockedBy, { milestone: `m${column}`, url: `https://github.com/o/r/issues/${id}` }))));
  const at = boxes(html);
  assert.deepEqual(Object.fromEntries(Object.entries(at).map(([id, b]) => [id, [b.x, b.y]])), sample.boxes);
  assert.deepEqual(sample.issues.map(([id]) => at[id].lane), sample.issues.map(([, column]) => column));
  const drawn = [...html.matchAll(/class="e( i)?" data-b="(\d+)" data-n="(\d+)" d="([^"]+)"/g)].map(m => [`${m[2]}>${m[3]}${m[1] ?? ''}`, m[4]]);
  assert.deepEqual(drawn, sample.arrows);
  const variables = css => Object.fromEntries([...css.matchAll(/(--\w+):([^;}]+)/g)].map(m => [m[1], m[2]]));
  assert.deepEqual(variables(html.match(/:root\{[^}]*\}/)[0]), variables(sample.colors));
  assert.deepEqual(variables(html.match(/:root\[data-theme=dark\]\{[^}]*\}/)[0]), variables(sample.darkColors));
  assert.deepEqual([...html.matchAll(/<p>.*?<\/p>/g)].map(m => m[0]), sample.text);
});

test('a finished issue changes neither the order nor the color of the columns', () => {
  const all = [issue(1, [], { milestone: 'Alap' }), issue(2, [1], { milestone: 'Bővítés' }), issue(3, [2], { milestone: 'Alap' })];
  const milestones = milestoneOrder(all);
  assert.deepEqual(milestones, ['Alap', 'Bővítés']);
  const lanes = (...issues) => Object.fromEntries(Object.entries(boxes(graphHtml({ ...graph(...issues), milestones }))).map(([id, b]) => [id, b.lane]));
  assert.deepEqual(lanes(...all), { 1: 0, 2: 1, 3: 0 });
  assert.deepEqual(lanes({ ...all[1], blockedBy: [] }, all[2]), { 2: 1, 3: 0 }, 'the first issue is done');
  assert.deepEqual(lanes({ ...all[1], blockedBy: [] }), { 2: 1 }, 'a milestone without an open issue keeps its color');
});

test('every column has its own color, however many milestones there are', () => {
  const html = graphHtml(graph(...Array.from({ length: 4000 }, (_, i) => issue(i + 1, [], { milestone: `m${i}` }))));
  const colors = [...html.split('@media')[0].matchAll(/--c\d+:([^;}]+)/g)].map(m => m[1]);
  assert.equal(colors.length, 4000);
  assert.equal(new Set(colors).size, 4000);
});

test('no arrow crosses a box and no two arrows share a place in a row', () => {
  const issues = Array.from({ length: 36 }, (_, i) => issue(i + 1, i < 6 ? [] : [i - 5, ...(i >= 18 ? [i - 17] : []), ...(i >= 30 ? [(i % 6) + 1] : [])], { milestone: `m${i % 3}` }));
  const html = graphHtml(graph(...issues));
  const at = Object.values(boxes(html));
  const passes = [...html.matchAll(/ ([\d.]+) (\d+)V\d+/g)].map(m => ({ x: Number(m[1]), y: Number(m[2]) }));
  assert.ok(passes.length > 0);
  for (const p of passes) for (const b of at.filter(b => b.y === p.y)) assert.ok(p.x < b.x || p.x > b.x + 138, `${p.x} crosses the box at ${b.x}`);
  assert.equal(new Set(passes.map(p => `${p.x} ${p.y}`)).size, passes.length);
});

test('an arrow passes a full row through the gap between two boxes when no place is left beside the row', () => {
  // One column with three rows of six: each issue of the last row also waits for one of the first row.
  const issues = Array.from({ length: 18 }, (_, i) => issue(i + 1, i < 6 ? [] : [i - 5, ...(i >= 12 ? [((i + 1) % 6) + 1] : [])]));
  const html = graphHtml(graph(...issues));
  const row = Object.values(boxes(html)).filter(b => b.y === 180).map(b => b.x);
  const passes = [...html.matchAll(/ ([\d.]+) 180V\d+/g)].map(m => Number(m[1]));
  assert.equal(passes.length, 6);
  assert.equal(new Set(passes).size, 6, 'no two arrows share a place');
  assert.equal(passes.filter(x => x > Math.min(...row) && x < Math.max(...row)).length >= 4, true, 'the arrows without a place beside the row use the gaps');
});

test('the arrowheads have a color of their own where the browser does not know context-stroke', () => {
  assert.match(graphHtml(graph(issue(1), issue(2, [1]))), /#a path\{fill:var\(--line\);fill:context-stroke\}/);
});

test('a planned issue without a url is a focusable box, not a link', () => {
  const html = graphHtml(graph(issue('urlap'), issue(4, ['urlap'], { url: 'https://github.com/o/r/issues/4' })));
  assert.match(html, /<g tabindex="0" class="n k0" data-n="urlap"><title>Cím urlap<\/title>/);
  assert.match(html, /<a href="https:\/\/github\.com\/o\/r\/issues\/4"[^>]*><title>#4 Cím 4<\/title>/);
  assert.match(html, /Kattintásra megnyílik/);
  assert.doesNotMatch(graphHtml(graph(issue('urlap'))), /Kattintásra megnyílik/);
});

test('text from the JSON is escaped', () => {
  const html = graphHtml(graph(issue('a"b', [], { title: '<script>x</script>', label: '<b>&', milestone: '<i>' })));
  assert.doesNotMatch(html, /<script>x|<b>|<i>|data-n="a"b"/);
});

test('the address of an issue, the name of the repository and the title of the graph are escaped', () => {
  const html = graphHtml({ ...graph(issue(1, [], { url: 'https://example.com/"><u>' })), repo: '</title><s>', title: '</h1><em>' });
  assert.match(html, /<a href="https:\/\/example\.com\/&#34;&#62;&#60;u&#62;"/);
  assert.match(html, /<title>&#60;\/title&#62;&#60;s&#62; &#60;\/h1&#62;&#60;em&#62;<\/title>/);
  assert.match(html, /<h1>&#60;\/h1&#62;&#60;em&#62;<\/h1>/);
});

test('identifiers and the title are escaped in the attributes of the drawing', () => {
  const html = graphHtml({ ...graph(issue('a"b'), issue('c"d', ['a"b'])), title: 'x"y' });
  assert.match(html, / data-b="a&#34;b" data-n="c&#34;d" d="/);
  assert.match(html, / aria-label="x&#34;y">/);
});

test('every mistake in the JSON is named in one run', () => {
  const fails = (data, ...patterns) => assert.throws(() => graphHtml(data), error => {
    assert.ok(error instanceof GraphError, String(error));
    for (const p of patterns) assert.match(error.message, p);
    return true;
  });
  fails({ ...graph(issue(1, [], { label: '' }), issue(1), issue(2, [], { label: 'Egy felirat, amely négy sorba férne csak bele, háromba nem', url: 'javascript:x' })), date: 'ma' },
    /#1: hiányzik a label/, /#1: az id kétszer szerepel/, /#2: a label nem fér el/, /#2: az url nem https/, /a date alakja/);
  fails(graph(issue(1, [7])), /#1: ismeretlen blokkoló: #7/);
  fails(graph(issue(1), issue(2, [1, 4]), issue(3, [2]), issue(4, [3])), /körkörös függőség: #2 vár rá: #4 vár rá: #3 vár rá: #2/);
  fails(graph(issue(1, [99], { label: '' })), /#1: hiányzik a label/, /#1: ismeretlen blokkoló: #99/);
  fails(graph(issue(1, [2]), issue(2, [1]), issue(3, [4]), issue(4, [3])), /#1 vár rá: #2 vár rá: #1/, /#3 vár rá: #4 vár rá: #3/);
  fails(graph(issue(1, [2], { label: '' }), issue(2, [1])), /#1: hiányzik a label/, /#1 vár rá: #2 vár rá: #1/);
  fails({ ...graph(issue(1)), date: '2026-02-30' }, /a date alakja/);
  assert.match(graphHtml({ ...graph(issue(1)), date: '2028-02-29' }), /2028\. február 29\./);
  fails(graph(), /hiányzik vagy üres/);
});

test('a label fits when it wraps into three lines of nineteen characters', () => {
  assert.deepEqual(wrap('CI: csak az érintett rész fut', 19), ['CI: csak az', 'érintett rész fut']);
  assert.equal(fitsBox('Néma hiba: tömbmetódus callbackje'), true);
  assert.equal(fitsBox('Megszentségteleníthetetlen'), false);
});
