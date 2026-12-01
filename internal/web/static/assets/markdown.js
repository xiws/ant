/* markdown.js — 安全的 Markdown 子集（先转义，白名单语法，禁止原始 HTML） */

import { el, copyButton } from './util.js';

const blockStart = /^\s{0,3}(#{1,6}\s*|[-+]\s*|\*\s+|\d+[.)]\s+|>|```|-{3,}\s*$|\*{3,}\s*$)/;

export function renderMarkdown(text) {
  const root = el('div', { class: 'md' });
  const source = String(text == null ? '' : text).replaceAll('\r\n', '\n');
  const lines = source.split('\n');
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    const fence = line.match(/^\s{0,3}```([^\s`]*)\s*$/);
    if (fence) {
      const lang = fence[1] || '';
      i += 1;
      const body = [];
      while (i < lines.length && !/^\s{0,3}```\s*$/.test(lines[i])) {
        body.push(lines[i]);
        i += 1;
      }
      if (i < lines.length) i += 1;
      root.appendChild(codeBlock(body.join('\n'), lang));
      continue;
    }
    if (/^\s*$/.test(line)) { i += 1; continue; }

    if (isTableStart(lines, i)) {
      i = appendTable(root, lines, i);
      continue;
    }

    const heading = line.match(/^\s{0,3}(#{1,6})\s*(\S.*)$/);
    if (heading) {
      const level = Math.min(4, heading[1].length);
      root.appendChild(el(`h${level}`, {}, inline(heading[2].trim())));
      i += 1;
      continue;
    }
    if (/^\s*(-{3,}|\*{3,})\s*$/.test(line)) {
      root.appendChild(el('hr'));
      i += 1;
      continue;
    }
    if (/^\s{0,3}>\s?/.test(line)) {
      const quote = [];
      while (i < lines.length && /^\s{0,3}>\s?/.test(lines[i])) {
        quote.push(lines[i].replace(/^\s{0,3}>\s?/, ''));
        i += 1;
      }
      root.appendChild(el('blockquote', {}, inline(quote.join(' '))));
      continue;
    }
    if (isBullet(line)) {
      const list = el('ul');
      while (i < lines.length && isBullet(lines[i])) {
        list.appendChild(el('li', {}, inline(bulletText(lines[i]))));
        i += 1;
      }
      root.appendChild(list);
      continue;
    }
    if (/^\s{0,3}\d+[.)]\s+/.test(line)) {
      const list = el('ol');
      while (i < lines.length && /^\s{0,3}\d+[.)]\s+/.test(lines[i])) {
        list.appendChild(el('li', {}, inline(lines[i].replace(/^\s{0,3}\d+[.)]\s+/, ''))));
        i += 1;
      }
      root.appendChild(list);
      continue;
    }

    const paragraph = [line.trim()];
    i += 1;
    while (i < lines.length && !/^\s*$/.test(lines[i]) && !blockStart.test(lines[i])) {
      if (isTableStart(lines, i)) break;
      paragraph.push(lines[i].trim());
      i += 1;
    }
    root.appendChild(el('p', {}, inline(paragraph.join(' '))));
  }
  return root;
}

function isTableStart(lines, i) {
  if (i + 1 >= lines.length) return false;
  const header = lines[i];
  const delimiter = lines[i + 1];
  // 表格必须有一段表头行与分隔行；分隔行必须含竖线，避免把 setext 标题/分隔线误判成表格。
  if (!hasUnescapedPipe(delimiter)) return false;
  if (!hasUnescapedPipe(header)) return false;
  if (/^\s{0,3}(#{1,6}\s*|[-+*]\s+|\d+[.)]\s+|>|```)/.test(header)) return false;
  const headerCells = splitTableRow(header);
  const aligns = parseTableAligns(delimiter);
  return aligns !== null && headerCells.length > 0 && headerCells.length === aligns.length;
}

function appendTable(root, lines, start) {
  const headerCells = splitTableRow(lines[start]);
  const aligns = parseTableAligns(lines[start + 1]);
  const table = el('table');
  const thead = el('thead');
  const headRow = el('tr');
  for (let col = 0; col < headerCells.length; col += 1) {
    headRow.appendChild(tableCell('th', headerCells[col], aligns[col]));
  }
  thead.appendChild(headRow);
  table.appendChild(thead);

  const tbody = el('tbody');
  let i = start + 2;
  while (i < lines.length && !/^\s*$/.test(lines[i]) && hasUnescapedPipe(lines[i])) {
    const cells = splitTableRow(lines[i]);
    const row = el('tr');
    for (let col = 0; col < headerCells.length; col += 1) {
      row.appendChild(tableCell('td', cells[col] || '', aligns[col]));
    }
    tbody.appendChild(row);
    i += 1;
  }
  table.appendChild(tbody);
  root.appendChild(table);
  return i;
}

function tableCell(tag, text, align) {
  const attrs = align ? { style: { textAlign: align } } : null;
  return el(tag, attrs, inline(text));
}

function parseTableAligns(line) {
  const cells = splitTableRow(line);
  if (cells.length === 0) return null;
  const aligns = [];
  for (const cell of cells) {
    const value = cell.trim();
    if (!/^:?-+:?$/.test(value)) return null;
    if (value.startsWith(':') && value.endsWith(':')) aligns.push('center');
    else if (value.endsWith(':')) aligns.push('right');
    else if (value.startsWith(':')) aligns.push('left');
    else aligns.push('');
  }
  return aligns;
}

function hasUnescapedPipe(line) {
  let escaped = false;
  for (const ch of String(line)) {
    if (ch === '\\') {
      escaped = !escaped;
      continue;
    }
    if (ch === '|' && !escaped) return true;
    escaped = false;
  }
  return false;
}

// 按未转义竖线切分表格行；支持 `\|` 形式的单元格内竖线。
function splitTableRow(line) {
  const source = String(line).trim();
  const cells = [];
  let buf = '';
  let escaped = false;
  let sawPipe = false;
  for (const ch of source) {
    if (escaped) {
      if (ch === '|') buf += '|';
      else buf += '\\' + ch;
      escaped = false;
      continue;
    }
    if (ch === '\\') {
      escaped = true;
      continue;
    }
    if (ch === '|') {
      cells.push(buf.trim());
      buf = '';
      sawPipe = true;
      continue;
    }
    buf += ch;
  }
  if (escaped) buf += '\\';
  cells.push(buf.trim());
  if (sawPipe && cells.length > 0 && cells[0] === '') cells.shift();
  if (sawPipe && cells.length > 0 && cells[cells.length - 1] === '') cells.pop();
  return cells;
}

function codeBlock(text, lang) {
  const wrapper = el('div', { class: 'code-block' });
  if (lang) wrapper.appendChild(el('span', { class: 'code-lang', text: lang }));
  wrapper.appendChild(copyButton(text, '复制', 'btn small ghost copy-btn'));
  const code = el('code', { text });
  wrapper.appendChild(el('pre', { class: lang ? `language-${lang}` : '' }, code));
  return wrapper;
}

function isBullet(line) {
  if (/^\s{0,3}\*\s+/.test(line)) return true;
  if (/^\s{0,3}[-+]\s*\S/.test(line)) return !/^\s{0,3}[-+]{3,}\s*$/.test(line);
  return false;
}

function bulletText(line) {
  return line.replace(/^\s{0,3}(\*\s+|[-+]\s*)/, '');
}

const inlinePattern = /(`[^`\n]+`|\*\*[^*\n]+\*\*|\*[^*\n]+\*|\[[^\]\n]+\]\([^)\s]+\))/g;

function inline(text) {
  const nodes = [];
  const source = String(text == null ? '' : text);
  let last = 0;
  for (const match of source.matchAll(inlinePattern)) {
    if (match.index > last) nodes.push(document.createTextNode(source.slice(last, match.index)));
    const token = match[0];
    if (token.startsWith('`')) {
      nodes.push(el('code', { text: token.slice(1, -1) }));
    } else if (token.startsWith('**')) {
      nodes.push(el('strong', {}, inline(token.slice(2, -2))));
    } else if (token.startsWith('*')) {
      nodes.push(el('em', {}, inline(token.slice(1, -1))));
    } else {
      const link = token.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
      const href = link ? safeHref(link[2]) : null;
      if (href) {
        nodes.push(el('a', {
          href,
          target: '_blank',
          rel: 'noopener noreferrer',
          text: link[1],
        }));
      } else {
        nodes.push(document.createTextNode(token));
      }
    }
    last = match.index + token.length;
  }
  if (last < source.length) nodes.push(document.createTextNode(source.slice(last)));
  return nodes;
}

function safeHref(raw) {
  const href = String(raw || '').trim();
  if (!href) return null;
  if (href.startsWith('http://') || href.startsWith('https://')) return href;
  if (href.startsWith('/') || href.startsWith('#') || href.startsWith('./') || href.startsWith('../')) return href;
  // 其他协议（javascript:/data: 等）一律不生成链接。
  return null;
}
