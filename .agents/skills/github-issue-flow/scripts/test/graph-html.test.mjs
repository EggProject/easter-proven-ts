import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { fitsBox, graphHtml, GraphError, milestoneOrder, wrap } from '../graph-html.mjs';

const issue = (id, blockedBy = [], extra = {}) => ({ id, title: 'Teljes cím', label: 'Felirat', milestone: 'v0.1', blockedBy, ...extra });
const graph = (...issues) => ({ title: 'Végrehajtási gráf', date: '2026-12-23', issues });
const boxes = html => Object.fromEntries([...html.matchAll(/class="n k(\d+)" data-n="([^"]+)"><title>[^<]*<\/title><rect x="([\d.]+)" y="([\d.]+)"/g)].map(match => [match[2], { lane: Number(match[1]), x: Number(match[3]), y: Number(match[4]) }]));
const arrows = html => [...html.matchAll(/class="e( i)?" data-b="([^"]+)" data-n="([^"]+)"/g)].map(match => ({ blocker: match[2], waiting: match[3], implied: Boolean(match[1]) }));

// Runs the script of the page on stand-in elements and gives back the boxes and arrows lit up for the pointed box.
function litFor(html, id, ...events) {
  const element = dataset => {
    const classes = new Set();
    const listeners = {};
    return { dataset, classes, listeners, classList: { toggle: (className, add) => (add ? classes.add(className) : classes.delete(className)) }, addEventListener: (type, listener) => { listeners[type] = listener; } };
  };
  const arrowElements = arrows(html).map(arrow => element({ b: arrow.blocker, n: arrow.waiting }));
  const boxElements = Object.keys(boxes(html)).map(boxId => element({ n: boxId }));
  const drawing = { ...element({}), querySelectorAll: selector => (selector === '.e' ? arrowElements : boxElements) };
  vm.runInNewContext(html.match(/<script>([\s\S]*?)<\/script>/)[1], { document: { getElementById: () => drawing } });
  const pointed = boxElements.find(box => box.dataset.n === id);
  const lit = () => ({
    boxes: boxElements.filter(box => box.classes.has('h')).map(box => box.dataset.n),
    arrows: arrowElements.filter(arrow => arrow.classes.has('h')).map(arrow => `${arrow.dataset.b}>${arrow.dataset.n}`).sort(),
    on: drawing.classes.has('on'),
  });
  return events.map(type => {
    pointed.listeners[type]();
    return lit();
  });
}

function fails(data, ...patterns) {
  assert.throws(() => graphHtml(data), error => {
    assert.ok(error instanceof GraphError, String(error));
    for (const pattern of patterns) assert.match(error.message, pattern);
    return true;
  });
}

test('the round of an issue is the longest chain of blockers before it', () => {
  const at = boxes(graphHtml(graph(issue(4), issue(1), issue(2, [1]), issue(3, [1, 2]))));
  assert.deepEqual([1, 2, 3, 4].map(id => (at[id].y - 74) / 106 + 1), [1, 2, 3, 1]);
  const given = boxes(graphHtml(graph(issue(1, [], { round: 99 }), issue(2, [1]))));
  assert.deepEqual([given[1].y, given[2].y], [74, 180], 'a round written in the JSON does not count');
  assert.ok(at[1].x < at[4].x, 'boxes of one round stand side by side, by number');
  const texts = boxes(graphHtml(graph(issue('2'), issue('1'))));
  assert.ok(texts[2].x < texts[1].x, 'boxes with a text id keep the order of the JSON');
});

test('an arrow that also follows from other arrows is hidden until it is highlighted', () => {
  const html = graphHtml(graph(issue(1), issue(2, [1]), issue(3, [1, 2])));
  assert.deepEqual(arrows(html), [{ blocker: '2', waiting: '3', implied: false }, { blocker: '1', waiting: '2', implied: false }, { blocker: '1', waiting: '3', implied: true }]);
  assert.match(html, /3 issue, 3 kör, 3 függőség; a már más úton is következő 1 nyíl csak kiemeléskor látszik\. Állapot: 2026\. december 23\.<\/p>/);
  assert.match(html, /\.e\.i\{display:none\}[\s\S]*\.on \.e\.h\{display:inline;/);
});

test('the page shows the day of the JSON also in a time zone behind UTC', () => {
  const { TZ } = process.env;
  process.env.TZ = 'America/New_York';
  try {
    assert.equal(new Date('2026-12-23').getDate(), 22, 'the time zone is in effect');
    assert.match(graphHtml(graph(issue(1))), /Állapot: 2026\. december 23\./);
  } finally {
    if (TZ === undefined) delete process.env.TZ;
    else process.env.TZ = TZ;
  }
});

test('a blocker written twice gives one arrow, and hidden arrows are mentioned only when there are any', () => {
  assert.match(graphHtml(graph(issue(1), issue(2, [1, '1']))), /2 issue, 2 kör, 1 függőség\. Állapot/);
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
  const header = milestone => [...graphHtml(graph(issue(1, [], { milestone }))).match(/<text class="mil m0"[^>]*>(.*?)<\/text>/)[1].matchAll(/>([^<]+)</g)].map(match => match[1]);
  assert.deepEqual(header('Megszentségteleníthetetlen kiadás'), ['Megszentségteleníth', 'etetlen kiadás']);
  assert.deepEqual(header('a'.repeat(60)), ['a'.repeat(19), 'a'.repeat(19), 'a'.repeat(19), 'aaa'], 'a long word breaks as often as it has to');
  assert.deepEqual(header('🚀'.repeat(20)), ['🚀'.repeat(19), '🚀'], 'an emoji is not cut in half');
});

test('a milestone name longer than three lines pushes the boxes and the end of the page down by a line each', () => {
  const places = milestone => {
    const html = graphHtml(graph(issue(1, [], { milestone })));
    return [boxes(html)[1].y, Number(html.match(/<svg [^>]* height="(\d+)"/)[1])];
  };
  const lines = count => Array(count).fill('tizennyolc karakter').join(' ');
  assert.deepEqual([3, 4, 6].map(count => places(lines(count))), [[74, 180], [90, 196], [122, 228]]);
});

test('a milestone name of one line stands lower above three or more boxes', () => {
  const headerY = (count, milestone) => Number(graphHtml(graph(...Array.from({ length: count }, (_, index) => issue(index + 1, [], { milestone })))).match(/class="mil m0" x="[^"]+" y="(\d+)"/)[1]);
  assert.deepEqual([headerY(2, 'v0.1'), headerY(3, 'v0.1'), headerY(3, 'két sor '.repeat(9))], [26, 34, 26]);
});

test('the page draws the approved sample: boxes, arrows, columns, colors and texts', () => {
  const sample = JSON.parse(readFileSync(new URL('./fixtures/sample-graph.json', import.meta.url), 'utf8'));
  const html = graphHtml(graph(...sample.issues.map(([id, column, blockedBy]) => issue(id, blockedBy, { milestone: `m${column}`, url: `https://github.com/o/r/issues/${id}` }))));
  const at = boxes(html);
  assert.deepEqual(Object.fromEntries(Object.entries(at).map(([id, box]) => [id, [box.x, box.y]])), sample.boxes);
  assert.deepEqual(sample.issues.map(([id]) => at[id].lane), sample.issues.map(([, column]) => column));
  const drawn = [...html.matchAll(/class="e( i)?" data-b="(\d+)" data-n="(\d+)" d="([^"]+)"/g)].map(match => [`${match[2]}>${match[3]}${match[1] ?? ''}`, match[4]]);
  assert.deepEqual(drawn, sample.arrows);
  const variables = css => Object.fromEntries([...css.matchAll(/(--\w+):([^;}]+)/g)].map(match => [match[1], match[2]]));
  assert.deepEqual(variables(html.match(/:root\{[^}]*\}/)[0]), variables(sample.colors));
  assert.deepEqual(variables(html.match(/:root\[data-theme=dark\]\{[^}]*\}/)[0]), variables(sample.darkColors));
  assert.deepEqual([...html.matchAll(/<p>.*?<\/p>/g)].map(match => match[0]), sample.text);
});

test('a finished issue changes neither the order nor the color of the columns', () => {
  const all = [issue(1, [], { milestone: 'Alap' }), issue(2, [1], { milestone: 'Bővítés' }), issue(3, [2], { milestone: 'Alap' })];
  const milestones = milestoneOrder(all);
  assert.deepEqual(milestones, ['Alap', 'Bővítés']);
  const lanes = (...issues) => Object.fromEntries(Object.entries(boxes(graphHtml({ ...graph(...issues), milestones }))).map(([id, box]) => [id, box.lane]));
  assert.deepEqual(lanes(...all), { 1: 0, 2: 1, 3: 0 });
  assert.deepEqual(lanes({ ...all[1], blockedBy: [] }, all[2]), { 2: 1, 3: 0 }, 'the first issue is done');
  assert.deepEqual(lanes({ ...all[1], blockedBy: [] }), { 2: 1 }, 'a milestone without an open issue keeps its color');
  assert.match(graphHtml({ ...graph({ ...all[1], blockedBy: [] }), milestones }), /\.k1 rect\{fill:/, 'the second column has its color rule also when it stands alone');
});

test('every column has its own color, however many milestones there are', () => {
  const html = graphHtml(graph(...Array.from({ length: 4000 }, (_, index) => issue(index + 1, [], { milestone: `m${index}` }))));
  const colors = [...html.split('@media')[0].matchAll(/--c\d+:([^;}]+)/g)].map(match => match[1]);
  assert.equal(colors.length, 4000);
  assert.equal(new Set(colors).size, 4000);
  const hues = colors.slice(5).map(color => Number(color.match(/([\d.]+)\)$/)[1]));
  assert.ok(hues.every(hue => [33, 85, 145, 255].every(fixedHue => Math.abs(fixedHue - hue) >= 15)), 'no later color looks like one of the first five');
});

test('no arrow crosses a box and no two arrows share a place in a row', () => {
  const issues = Array.from({ length: 36 }, (_, index) => issue(index + 1, index < 6 ? [] : [index - 5, ...(index >= 18 ? [index - 17] : []), ...(index >= 30 ? [(index % 6) + 1] : [])], { milestone: `m${index % 3}` }));
  const html = graphHtml(graph(...issues));
  const at = Object.values(boxes(html));
  const passes = [...html.matchAll(/ ([\d.]+) (\d+)V\d+/g)].map(match => ({ x: Number(match[1]), y: Number(match[2]) }));
  assert.ok(passes.length > 0);
  for (const pass of passes) for (const box of at.filter(box => box.y === pass.y)) assert.ok(pass.x < box.x || pass.x > box.x + 138, `${pass.x} crosses the box at ${box.x}`);
  assert.equal(new Set(passes.map(pass => `${pass.x} ${pass.y}`)).size, passes.length);
});

test('an arrow passes a full row through the gap between two boxes when no place is left beside the row', () => {
  // One column with three rows of six: each issue of the last row also waits for one of the first row.
  const issues = Array.from({ length: 18 }, (_, index) => issue(index + 1, index < 6 ? [] : [index - 5, ...(index >= 12 ? [((index + 1) % 6) + 1] : [])]));
  const html = graphHtml(graph(...issues));
  const row = Object.values(boxes(html)).filter(box => box.y === 180).map(box => box.x);
  const passes = [...html.matchAll(/ ([\d.]+) 180V\d+/g)].map(match => Number(match[1]));
  assert.equal(passes.length, 6);
  assert.equal(new Set(passes).size, 6, 'no two arrows share a place');
  assert.equal(passes.filter(x => x > Math.min(...row) && x < Math.max(...row)).length >= 4, true, 'the arrows without a place beside the row use the gaps');
});

test('two arrows share a place when a full row has no other place left', () => {
  // As above, but each issue of the last row waits for two of the first row.
  const issues = Array.from({ length: 18 }, (_, index) => issue(index + 1, index < 6 ? [] : [index - 5, ...(index >= 12 ? [((index + 1) % 6) + 1, ((index + 2) % 6) + 1] : [])]));
  const passes = [...graphHtml(graph(...issues)).matchAll(/ ([\d.]+) 180V\d+/g)].map(match => match[1]);
  assert.equal(passes.length, 12);
  assert.ok(new Set(passes).size < 12);
});

test('the arrowheads have a color of their own where the browser does not know context-stroke', () => {
  assert.match(graphHtml(graph(issue(1), issue(2, [1]))), /#a path\{fill:var\(--line\);fill:context-stroke\}/);
});

test('a planned issue without a url is a focusable box, not a link', () => {
  const html = graphHtml(graph(issue('urlap'), issue(4, ['urlap'], { url: 'https://github.com/o/r/issues/4' })));
  assert.match(html, /<g tabindex="0" class="n k0" data-n="urlap"><title>Teljes cím<\/title>/);
  assert.match(html, /<a href="https:\/\/github\.com\/o\/r\/issues\/4"[^>]*><title>#4 Teljes cím<\/title>/);
  assert.match(html, /Kattintásra megnyílik/);
  assert.doesNotMatch(graphHtml(graph(issue('urlap'))), /Kattintásra megnyílik/);
});

test('the page an issue opens in gets no handle on the graph', () => {
  assert.match(graphHtml(graph(issue(4, [], { url: 'https://github.com/o/r/issues/4' }))), /<a href="[^"]+" target="_blank" rel="noopener" /);
});

test('without a repository the page has only the title of the graph', () => {
  assert.match(graphHtml(graph(issue(1))), /<title>Végrehajtási gráf<\/title>/);
});

test('text from the JSON is escaped', () => {
  const html = graphHtml(graph(issue('a"b', [], { title: '<script>x</script>', label: '<b>&', milestone: '<i>' })));
  assert.doesNotMatch(html, /<script>x|<b>|<i>|data-n="a"b"/);
  assert.match(graphHtml(graph(issue(1, [], { title: `&lt; "d'E"` }))), /<title>#1 &#38;lt; &#34;d&#39;E&#34;<\/title>/);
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

test('mistakes in different fields are named in one run', () => {
  fails({ ...graph(issue(1, [], { label: '' }), issue(1), issue(2, [], { label: 'Egy felirat, amely négy sorba férne csak bele, háromba nem', url: 'javascript:x' })), date: 'ma' },
    /#1: hiányzik a label/, /#1: az id kétszer szerepel/, /#2: a label nem fér el/, /#2: az url nem https/, /a date alakja/);
  fails(graph(issue(1, [7])), /#1: ismeretlen blokkoló: #7/);
  fails(graph(issue(1, [99], { label: '' })), /#1: hiányzik a label/, /#1: ismeretlen blokkoló: #99/);
  fails(graph(issue(1, [2], { label: '' }), issue(2, [1])), /#1: hiányzik a label/, /#1 vár rá: #2 vár rá: #1/);
  fails({ ...graph(issue(1)), date: '2026-02-30' }, /a date alakja/);
  assert.match(graphHtml({ ...graph(issue(1)), date: '2028-02-29' }), /2028\. február 29\./);
});

test('a JSON without issues still gets its other mistakes named', () => {
  fails({ issues: [], date: 'ma' }, /issues listája hiányzik vagy üres/, /^hiányzik a title$/m, /a date alakja/);
  fails({ issues: {}, date: 'ma' }, /issues listája hiányzik vagy üres/, /^hiányzik a title$/m, /a date alakja/);
  fails(null, /issues listája hiányzik vagy üres/, /^hiányzik a title$/m, /a date alakja/);
});

test('an issue with a bad id still gets its other mistakes named', () => {
  for (const id of [undefined, null, 0, -1, 1.5, '', ' ', { toString: 1 }]) fails(graph(issue(id, [7], { label: '' })), /a\(z\) 1\. issue id-je nem issue-szám és nem szöveg/, /a\(z\) 1\. issue: hiányzik a label/, /a\(z\) 1\. issue: ismeretlen blokkoló: #7/);
  fails(graph(issue(1), null), /a\(z\) 2\. issue id-je nem issue-szám és nem szöveg/);
});

test('a field with a value of the wrong kind is named', () => {
  for (const wrong of ['', 5, ['x'], { toString: 1 }]) {
    fails({ ...graph(issue(1)), title: wrong }, /^hiányzik a title$/m);
    fails({ ...graph(issue(1)), date: wrong }, /^a date alakja ÉÉÉÉ-HH-NN, létező nap$/m);
    fails({ ...graph(issue(1)), milestones: [wrong] }, /^a milestones nem nevek listája$/m);
    fails(graph(issue(1, [], { title: wrong })), /^#1: hiányzik a title$/m);
    fails(graph(issue(1, [], { label: wrong })), /^#1: hiányzik a label \(rövid felirat\)$/m);
    fails(graph(issue(1, [], { milestone: wrong })), /^#1: a milestone név vagy null$/m);
    fails(graph(issue(1, [], { url: wrong })), /^#1: az url nem https:\/\/ kezdetű$/m);
  }
  for (const wrong of [5, ['x'], { toString: 1 }]) {
    fails({ ...graph(issue(1)), repo: wrong }, /^a repo nem szöveg$/m);
    fails({ ...graph(issue(1)), milestones: { wrong } }, /^a milestones nem nevek listája$/m);
  }
  for (const wrong of [null, 2, '2', { toString: 1 }]) fails(graph(issue(1, wrong)), /^#1: a blockedBy nem lista$/m);
  for (const wrong of [null, 0, '', ['1'], { toString: 1 }]) fails(graph(issue(1), issue(2, [1, wrong])), /^#2: a blockedBy egyik eleme nem issue-szám és nem szöveg$/m);
});

test('an address that does not start with https:// is refused', () => {
  fails(graph(issue(1, [], { url: 'http://example.com' })), /^#1: az url nem https:\/\/ kezdetű$/m);
  fails(graph(issue(1, [], { url: 'javascript:x//https://' })), /^#1: az url nem https:\/\/ kezdetű$/m);
  fails(graph(issue(1, [], { url: ['https://example.com'] })), /^#1: az url nem https:\/\/ kezdetű$/m);
});

test('every cycle that shares no issue with another one is named', () => {
  fails(graph(issue(1), issue(2, [1, 4]), issue(3, [2]), issue(4, [3])), /körkörös függőség: #2 vár rá: #4 vár rá: #3 vár rá: #2/);
  fails(graph(issue(1, [2]), issue(2, [1]), issue(3, [4]), issue(4, [3])), /#1 vár rá: #2 vár rá: #1/, /#3 vár rá: #4 vár rá: #3/);
  fails(graph(issue(1, [2, 3]), issue(2, [1]), issue(3, [1])), /#1 vár rá: #2 vár rá: #1/);
  fails(graph(issue(1, [3]), issue(3, [1])), /#1 vár rá: #3 vár rá: #1/);
  fails(graph(issue(1, [2]), issue(2, [3]), issue(3, [2])), /^körkörös függőség: #2 vár rá: #3 vár rá: #2$/m);
});

test('a label fits when it wraps into three lines of nineteen characters', () => {
  assert.deepEqual(wrap('CI: csak az érintett rész fut', 19), ['CI: csak az', 'érintett rész fut']);
  assert.equal(fitsBox('Néma hiba: tömbmetódus callbackje'), true);
  assert.equal(fitsBox('Megszentségteleníthetetlen'), false);
});
