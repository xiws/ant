package web

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestMarkdownRendererTables 直接执行 assets/markdown.js 的表格渲染用例。
// 前端是零构建代码，CI 不要求 Node；没有 Node 时跳过，本地/有 Node 的 CI 会做真实解析验证。
func TestMarkdownRendererTables(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping markdown.js integration test")
	}
	markdown, err := staticFS.ReadFile("static/assets/markdown.js")
	if err != nil {
		t.Fatal(err)
	}
	util, err := staticFS.ReadFile("static/assets/util.js")
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{\"type\":\"module\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "markdown.js"), markdown, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "util.js"), util, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "table_test.mjs"), []byte(markdownTableTest), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(node, filepath.Join(dir, "table_test.mjs"))
	cmd.Dir = dir
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		t.Fatalf("node table test failed: %v\n%s", runErr, out)
	}
}

const markdownTableTest = `import assert from 'node:assert/strict';
import { renderMarkdown } from './markdown.js';

class DomNode {
  constructor(nodeType) {
    this.nodeType = nodeType;
    this.parentNode = null;
  }
}

class DomText extends DomNode {
  constructor(text) {
    super(3);
    this._text = String(text);
  }
  get textContent() { return this._text; }
  set textContent(value) { this._text = String(value); }
}

class DomElement extends DomNode {
  constructor(tag) {
    super(1);
    this.tagName = tag;
    this.children = [];
    this.attributes = {};
    this.className = '';
    this.style = {};
    this.dataset = {};
    this._text = null;
  }
  appendChild(child) {
    child.parentNode = this;
    this.children.push(child);
    return child;
  }
  removeChild(child) {
    this.children = this.children.filter((c) => c !== child);
    child.parentNode = null;
    return child;
  }
  get firstChild() { return this.children[0] || null; }
  setAttribute(key, value) { this.attributes[key] = String(value); }
  addEventListener() {}
  get textContent() {
    if (this._text !== null) return this._text;
    return this.children.map((child) => child.textContent || '').join('');
  }
  set textContent(value) {
    this._text = String(value);
    this.children = [];
  }
}

globalThis.Node = DomNode;
globalThis.document = {
  createElement: (tag) => new DomElement(tag),
  createTextNode: (text) => new DomText(text),
};

function collect(node, tag, out = []) {
  if (node.tagName === tag) out.push(node);
  for (const child of node.children || []) collect(child, tag, out);
  return out;
}

function one(root, tag) {
  const found = collect(root, tag);
  assert.equal(found.length, 1, 'expected one <' + tag + '>, got ' + found.length);
  return found[0];
}

// GFM 基本表格、对齐、行内语法和转义竖线。
const basic = renderMarkdown([
  '| 名称 | 数量 | 说明 |',
  '| :--- | ---: | :---: |',
  '| \x60a\x60 | 1 | **粗体** |',
  '| b | 22 | 文本 \\| 竖线 |',
].join('\n'));
const table = one(basic, 'table');
const headers = collect(table, 'th');
assert.equal(headers.length, 3);
assert.equal(headers[0].style.textAlign, 'left');
assert.equal(headers[1].style.textAlign, 'right');
assert.equal(headers[2].style.textAlign, 'center');
const bodyRows = collect(one(table, 'tbody'), 'tr');
assert.equal(bodyRows.length, 2);
assert.equal(bodyRows[0].children[0].textContent, 'a');
assert.equal(bodyRows[0].children[2].textContent, '粗体');
assert.ok(bodyRows[1].children[2].textContent.includes('文本 | 竖线'));

// 无首尾竖线的表格。
const noOuterPipes = renderMarkdown('列一 | 列二\n--- | ---\nx | y');
const noOuterTable = one(noOuterPipes, 'table');
assert.equal(collect(noOuterTable, 'th').length, 2);
assert.equal(collect(one(noOuterTable, 'tbody'), 'tr').length, 1);

// 单列表格。
const single = renderMarkdown('| 标题 |\n| --- |\n| 值 |');
assert.equal(collect(one(single, 'table'), 'th').length, 1);

// 表格前后仍有其他块级元素。
const surrounding = renderMarkdown('前言段落。\n\n| h |\n| --- |\n| v |\n\n- 之后列表');
one(surrounding, 'table');
one(surrounding, 'ul');

// 不误判：缺少分隔行、分隔行不合法、只有分隔行。
for (const [name, input] of [
  ['no delimiter', 'a | b\n普通行'],
  ['bad delimiter', '| a | b |\n| --- | nope |\n| x | y |'],
  ['only delimiter', '--- | ---'],
  ['setext-like', 'a | b\n---'],
]) {
  assert.equal(collect(renderMarkdown(input), 'table').length, 0, name);
}

// 原有语法回归。
const regression = renderMarkdown('## 标题\n\n- 一\n- 二\n\n\x60\x60\x60go\nfmt.Println("hi")\n\x60\x60\x60\n\n普通 **粗** \x60code\x60 [链接](https://example.com)');
one(regression, 'h2');
one(regression, 'ul');
one(regression, 'pre');
one(regression, 'strong');
one(regression, 'a');
assert.ok(!regression.textContent.includes('## 标题'));

console.log('markdown table tests: ok');
`
