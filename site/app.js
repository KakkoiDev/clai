const $ = (s) => document.querySelector(s);
const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const LEVEL_ORDER = ['easy', 'hard', 'L2', 'L3', 'L4', 'L4F', 'L5'];
const CLIS = [['human', 'Human CLI'], ['ai', 'AI CLI']];
let DATA;

function median(xs) {
  const v = xs.filter((x) => x != null).sort((a, b) => a - b);
  if (!v.length) return null;
  const m = v.length >> 1;
  return v.length % 2 ? v[m] : (v[m - 1] + v[m]) / 2;
}
const tokens = (r) => (r.context_tokens ?? 0) + (r.output_tokens ?? 0);
const fmtS = (x) => (x == null ? '-' : `${Math.round(x)} s`);
const fmtN = (x) => (x == null ? '-' : String(Math.round(x)));
const fmtK = (x) => (x == null ? '-' : `${(x / 1000).toFixed(1)}K`);

function taskKey(t) {
  const lv = t.startsWith('L') ? t.split('-')[0] : t.startsWith('X') ? 'hard' : 'easy';
  const n = t.startsWith('L') ? Number(t.split('-')[1]) : t;
  return [LEVEL_ORDER.indexOf(lv), typeof n === 'number' ? n : 0, String(n)];
}
function cmpTask(a, b) {
  const x = taskKey(a), y = taskKey(b);
  return x[0] - y[0] || x[1] - y[1] || x[2].localeCompare(y[2], 'en', { numeric: true });
}

function fill(sel, values, labels, all) {
  sel.innerHTML = (all ? `<option value="">${all}</option>` : '') +
    values.map((v) => `<option value="${esc(v)}">${esc(labels ? labels[v] || v : v)}</option>`).join('');
}

function bench() { return DATA.benches.find((b) => b.id === $('#f-bench').value); }

// 'Human CLI V1': the CLI with the version the chosen bench ran.
const cliName = (c) => `${CLIS.find(([x]) => x === c)[1]} ${bench().versions[c]}`;

const promptOf = (t) => bench().prompts[t] || DATA.tasks[t].prompt;

function onBench() {
  const b = bench();
  $('#bench-about').textContent = b.about;
  CLIS.forEach(([c]) => {
    $(`#tasks th.${c}`).textContent = cliName(c);
    $(`#f-cli option[value=${c}]`).textContent = cliName(c);
  });
  const levels = LEVEL_ORDER.filter((l) => b.rows.some((r) => r.level === l));
  fill($('#f-level'), levels, null, 'all levels');
  const models = [...new Set(b.rows.map((r) => r.model))];
  fill($('#f-model'), models, null, models.length > 1 ? 'all models' : null);
  renderLevels();
  render();
}

function rows() {
  const lv = $('#f-level').value, m = $('#f-model').value;
  return bench().rows.filter((r) => (!lv || r.level === lv) && (!m || r.model === m));
}

function stats(rs) {
  return {
    n: rs.length,
    pass: rs.filter((r) => r.ok).length,
    timeouts: rs.filter((r) => r.timed_out).length,
    time: median(rs.map((r) => r.wall_s)),
    steps: median(rs.map((r) => r.tool_calls)),
    tokens: median(rs.map(tokens)),
    total: rs.reduce((s, r) => s + tokens(r), 0),
  };
}

const percent = (s) => `${((100 * s.pass) / s.n).toFixed(1)}%`;

function renderLevels() {
  const b = bench();
  const models = [...new Set(b.rows.map((r) => r.model))].sort();
  const levels = LEVEL_ORDER.filter((l) => b.rows.some((r) => r.level === l));
  const cell = (rs) => {
    if (!rs.length) return '<td class="num">-</td>';
    const s = stats(rs);
    return `<td class="num"><b>${percent(s)}</b> <span class="frac">${s.pass}/${s.n}</span>` +
      `<span class="level">${fmtS(s.time)}, ${fmtN(s.steps)} steps, ${fmtK(s.tokens)} tokens</span></td>`;
  };
  const line = (label, about, rs) => `<tr><td><b>${esc(label)}</b><span class="level">${esc(about)}</span></td>` +
    models.map((m) => CLIS.map(([c]) => cell(rs.filter((r) => r.model === m && r.cli === c))).join('')).join('') + '</tr>';
  $('#matrix thead').innerHTML = `<tr><th rowspan="2">Level</th>${models.map((m) => `<th colspan="2">${esc(m)}</th>`).join('')}</tr>` +
    `<tr>${models.map(() => CLIS.map(([c]) => `<th class="${c}">${esc(cliName(c))}</th>`).join('')).join('')}</tr>`;
  $('#matrix tbody').innerHTML = line('All levels', '', b.rows) +
    levels.map((l) => line(l, DATA.levels[l] || '', b.rows.filter((r) => r.level === l))).join('');
}

function render() {
  const rs = rows();
  const cli = $('#f-cli').value;
  const shown = CLIS.filter(([c]) => !cli || c === cli);
  const lv = $('#f-level').value;
  $('#summary').innerHTML = shown.map(([c]) => {
    const s = stats(rs.filter((r) => r.cli === c));
    return `<div class="card ${c}"><h3>${esc(cliName(c))}</h3><dl>
      <dt>Passed</dt><dd>${s.pass} of ${s.n} runs</dd>
      <dt>Timed out</dt><dd>${s.timeouts}</dd>
      <dt>Median time</dt><dd>${fmtS(s.time)}</dd>
      <dt>Median steps</dt><dd>${fmtN(s.steps)}</dd>
      <dt>Median tokens</dt><dd>${fmtK(s.tokens)}</dd>
      <dt>All tokens</dt><dd>${fmtK(s.total)}</dd></dl></div>`;
  }).join('') + (lv ? `<div class="card"><h3>${esc(lv)}</h3><p>${esc(DATA.levels[lv] || '')}</p></div>` : '');

  document.querySelectorAll('#tasks th.human').forEach((th) => (th.hidden = cli === 'ai'));
  document.querySelectorAll('#tasks th.ai').forEach((th) => (th.hidden = cli === 'human'));
  const failed = $('#f-result').value === 'failed';
  const tasks = [...new Set(rs.filter((r) => !failed || (!r.ok && (!cli || r.cli === cli))).map((r) => r.task))].sort(cmpTask);
  const body = $('#tasks tbody');
  body.innerHTML = tasks.map((t) => {
    const cells = shown.map(([c]) => {
      const s = stats(rs.filter((r) => r.task === t && r.cli === c));
      if (!s.n) return '<td class="num">-</td>'.repeat(4);
      const cls = s.pass === s.n ? 'ok' : s.pass === 0 ? 'bad' : '';
      return `<td class="num ${cls}">${s.pass}/${s.n}</td><td class="num">${fmtS(s.time)}</td>` +
        `<td class="num">${fmtN(s.steps)}</td><td class="num">${fmtK(s.tokens)}</td>`;
    }).join('');
    const lvl = t.startsWith('L') ? t.split('-')[0] : t.startsWith('X') ? 'hard' : 'easy';
    return `<tr class="task" data-task="${esc(t)}"><td><b>${esc(t)}</b><span class="level">${esc(lvl)}</span></td>` +
      `<td class="req"><b>${esc(DATA.tasks[t].about)}</b><br>${esc(promptOf(t))}<span class="level">To pass: ${esc(DATA.tasks[t].judged)}</span></td>${cells}</tr>`;
  }).join('');
}

function toggle(tr) {
  const next = tr.nextElementSibling;
  if (next && next.classList.contains('detail')) { next.remove(); return; }
  const t = tr.dataset.task, info = DATA.tasks[t];
  const cli = $('#f-cli').value;
  const runs = rows().filter((r) => r.task === t && (!cli || r.cli === cli))
    .sort((a, b) => a.cli.localeCompare(b.cli) || a.model.localeCompare(b.model) || a.rep - b.rep);
  const td = document.createElement('td');
  td.colSpan = tr.children.length;
  td.innerHTML = `<p><b>What it tests:</b> ${esc(info.about)}</p><p><b>Request:</b> ${esc(promptOf(t))}</p><p><b>To pass:</b> ${esc(info.judged)}</p>
    <table><thead><tr><th>CLI</th><th>Model</th><th>Rep</th><th>Result</th><th>Time</th><th>Steps</th><th>Failed steps</th><th>Tokens</th></tr></thead>
    <tbody>${runs.map((r) => `<tr><td>${esc(cliName(r.cli))}</td><td>${esc(r.model)}</td><td>${r.rep}</td>
      <td class="${r.ok ? 'ok' : 'bad'}">${r.ok ? 'pass' : r.timed_out ? 'timeout' : 'fail'}</td>
      <td class="num">${fmtS(r.wall_s)}</td><td class="num">${fmtN(r.tool_calls)}</td><td class="num">${fmtN(r.failed_calls)}</td>
      <td class="num">${fmtK(tokens(r))}</td></tr>`).join('')}</tbody></table>`;
  const row = document.createElement('tr');
  row.className = 'detail';
  row.appendChild(td);
  tr.after(row);
}

fetch('data.json').then((r) => r.json()).then((d) => {
  DATA = d;
  const sel = $('#f-bench');
  sel.innerHTML = d.benches.map((b) => `<option value="${esc(b.id)}">${esc(b.title)}</option>`).join('');
  sel.onchange = onBench;
  $('#f-level').onchange = render;
  $('#f-model').onchange = render;
  $('#f-cli').onchange = render;
  $('#f-result').onchange = render;
  $('#tasks tbody').onclick = (e) => {
    const tr = e.target.closest('tr.task'); if (tr) toggle(tr);
  };
  onBench();
});
