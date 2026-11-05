# OpenRead 后端（Go）实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 实现 OpenRead 的 Go 后端：epub 导入预处理（解包/分词/断句/等级标注）、账号权限、书库、进度、整句翻译（火山 TextTranslate）与 AI 精讲（DeepSeek flash）的 REST API + 静态托管，全部带测试。

**Architecture:** 单体 Go 服务 + 单个 SQLite 文件。epub 在导入时于服务端一次性解包、清洗、分词、断句、按 ECDICT 打等级标签，产出「逐词 span 包裹」的章节 HTML 存库；前端只负责按用户勾选等级渲染划线。翻译/AI 由后端代发（注入 Key），非管理员接口绝不返回 Key。

**Tech Stack:** Go 1.27、`modernc.org/sqlite`（纯 Go、免 CGO）、`golang.org/x/crypto/bcrypt`、`golang.org/x/net/html`、标准库 `net/http`（1.22+ 方法路由）+ `archive/zip` + `encoding/xml`。测试用 `testing` + `net/http/httptest`。

**Spec:** `docs/superpowers/specs/2026-11-05-openread-design.md`（本计划据其展开，执行者两份一起读）。

## Global Constraints

- 后端 Go；SQLite 单文件存储（`modernc.org/sqlite`，免 CGO）。
- 词典：ECDICT 完整 SQLite 版，导入为 app 内 `words` + `lemma_index` 两张表（见 Task 2）。
- 整句翻译：火山引擎**通用文本翻译（TextTranslate）**，`en` → `zh`。
- AI 精讲：DeepSeek 模型 `deepseek-flash`，OpenAI 兼容 `chat/completions`（base URL `https://api.deepseek.com`）。
- 角色两级：`admin` / `reader`；**API Key 仅存服务端、任何接口不返回给非 admin**；翻译/AI 由后端代发。
- 密码 bcrypt 哈希；会话 token 存库（`sessions` 表）。
- 翻译与 AI 都按句缓存到 `cache` 表，同一句不重复请求。
- 阅读进度按 `user × book`，记录章节 + 句子锚点（滚动模式）。
- 目标服务器约 25G 磁盘、2G+ 内存。
- Git：每次提交信息末尾附 `Co-Authored-By: Claude Code <noreply@anthropic.com>`。
- 真实 ECDICT 完整版需从 skywind3000/ECDICT releases 下载（如 `ecdict-sqlite-28.zip`），路径经配置传入；测试用内存构造的小库，不依赖真实文件。

## Review Focus

1. **畸形/损坏 epub**（非 zip、缺 container.xml / OPF、spine 断裂）→ 导入返回清晰错误、不留半成品，进程不崩。
2. **不在 ECDICT 原形里的变形词**（如 `acknowledged`）→ 经 `exchange` 词形数据还原到 `acknowledge`；仍查不到则标「未收录」（`data-l=""`），不报错。
3. **空白/纯标点的「句子」** → 翻译与 AI 返回明确结果或跳过，不 500、不泄露堆栈。
4. **未配置 API Key** 时调用翻译/AI → 返回 `409`「未配置」错误，不泄露 Key 或堆栈。
5. **进度恢复到越界锚点**（书结构变化导致 chapter/sentence 越界）→ 钳制到合法范围，不崩。

---

### Task 1: 项目脚手架 + 配置 + SQLite Schema

**Files:**
- Create: `go.mod`
- Create: `.gitignore`
- Create: `cmd/openread/main.go`
- Create: `internal/config/config.go`
- Create: `internal/db/db.go`
- Create: `internal/db/schema.sql`

**Interfaces:**
- Produces: `config.Load() (Config, error)`；`Config` 含 `Port, DBPath, DataDir, DeepSeekAPIKey, DeepSeekModel, DeepSeekBaseURL, VolcAccessKey, VolcSecretKey`（均为 string）。
- Produces: `db.Open(path string) (*sql.DB, error)`（打开并跑迁移）。

- [ ] **Step 1: 初始化仓库与模块**

Run: `cd /home/gomkiri/workspace/OpenRead && git init && go mod init openread && go get modernc.org/sqlite golang.org/x/crypto/bcrypt golang.org/x/net/html`

- [ ] **Step 2: 写 `.gitignore`**

内容：`.superpowers/`、`data/`、`openread.db`、`web/node_modules/`、`web/dist/`、`*.epub`、`.DS_Store`。

- [ ] **Step 3: 写失败测试 `internal/config/config_test.go`**

```go
func TestLoadDefaults(t *testing.T) {
    cfg, err := config.Load() // 无任何 env
    if err != nil { t.Fatal(err) }
    if cfg.Port != "8080" || cfg.DBPath != "openread.db" || cfg.DataDir != "./data" {
        t.Fatalf("bad defaults: %+v", cfg)
    }
    if cfg.DeepSeekModel != "deepseek-flash" || cfg.DeepSeekBaseURL != "https://api.deepseek.com" {
        t.Fatalf("bad deepseek defaults: %+v", cfg)
    }
}
```

- [ ] **Step 4: 跑测试确认失败**

Run: `go test ./internal/config/ -run TestLoadDefaults -v`
Expected: FAIL（`config` 未定义）。

- [ ] **Step 5: 实现 `internal/config/config.go`**

`Load()` 从环境变量读：`OPENREAD_PORT`、`OPENREAD_DB`、`OPENREAD_DATA_DIR`、`DEEPSEEK_API_KEY`、`DEEPSEEK_MODEL`、`DEEPSEEK_BASE_URL`、`VOLC_ACCESS_KEY`、`VOLC_SECRET_KEY`；缺省用上述默认值。

- [ ] **Step 6: 写 `internal/db/schema.sql` 与 `internal/db/db.go`**

`schema.sql`（`go:embed` 进 db.go）建表：

```sql
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY, username TEXT UNIQUE NOT NULL,
  password_hash TEXT NOT NULL, role TEXT NOT NULL DEFAULT 'reader'
    CHECK (role IN ('admin','reader')),
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS sessions (
  token TEXT PRIMARY KEY, user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY, value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS words (
  word TEXT PRIMARY KEY, phonetic TEXT NOT NULL DEFAULT '',
  definition TEXT NOT NULL DEFAULT '', translation TEXT NOT NULL DEFAULT '',
  levels TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS lemma_index (
  surface TEXT PRIMARY KEY, base TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS books (
  id INTEGER PRIMARY KEY, title TEXT NOT NULL, author TEXT NOT NULL DEFAULT '',
  cover_path TEXT NOT NULL DEFAULT '', file_path TEXT NOT NULL,
  imported_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS chapters (
  id INTEGER PRIMARY KEY, book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  idx INTEGER NOT NULL, title TEXT NOT NULL DEFAULT '', html TEXT NOT NULL,
  UNIQUE(book_id, idx)
);
CREATE TABLE IF NOT EXISTS progress (
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  book_id INTEGER NOT NULL REFERENCES books(id) ON DELETE CASCADE,
  chapter_idx INTEGER NOT NULL DEFAULT 0, sentence_idx INTEGER NOT NULL DEFAULT 0,
  percent REAL NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL DEFAULT (datetime('now')),
  PRIMARY KEY (user_id, book_id)
);
CREATE TABLE IF NOT EXISTS cache (
  kind TEXT NOT NULL, key TEXT NOT NULL, value TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  PRIMARY KEY (kind, key)
);
```

`db.Open(path)` 打开 SQLite 并执行嵌入的 schema（幂等）。

- [ ] **Step 7: 写并跑迁移冒烟测试**

Run: `go test ./internal/db/ -run TestOpenMigrate -v`（测试打开临时库、二次 Open 幂等、八张表存在）。
Expected: PASS。

- [ ] **Step 8: 提交**

```bash
git add go.mod go.sum .gitignore cmd internal
git commit -m "chore: scaffold go module, config, sqlite schema"
```

---

### Task 2: ECDICT 导入 + 查询（含词形还原）

**Files:**
- Create: `internal/ecdict/import.go`
- Create: `internal/ecdict/lookup.go`
- Test: `internal/ecdict/ecdict_test.go`

**Interfaces:**
- Produces: `ecdict.Import(db *sql.DB, ecdictPath string) error`（读 ECDICT SQLite 的 `stardict` 表，写 `words` 与 `lemma_index`）。
- Produces: `type WordInfo struct { Word, Phonetic, Definition, Translation string; Levels []string }`
- Produces: `ecdict.Lookup(db *sql.DB, surface string) (WordInfo, bool)`（小写化 + 去首尾标点 → `lemma_index[surface]` → `words[base]`，`levels` 拆成 []string）。

- [ ] **Step 1: 写失败测试 `internal/ecdict/ecdict_test.go`**

测试内用 `database/sql` 构造一个临时 ECDICT 库（表 `stardict(id, word, phonetic, translation, tag, exchange)`），塞两行：`acknowledge`（tag `gk cet4 cet6`，exchange `d:acknowledged`）与 `truth`（tag `gk`，exchange 空）。再调用 `Import` 到 app 库，断言：

```go
func TestLookupResolvesInflection(t *testing.T) {
    // ... Import ...
    wi, ok := ecdict.Lookup(appDB, "acknowledged,") // 带标点 + 变形
    if !ok || wi.Word != "acknowledge" { t.Fatalf("resolve failed: %+v ok=%v", wi, ok) }
    if len(wi.Levels) != 3 { t.Fatalf("levels: %v", wi.Levels) }
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/ecdict/ -run TestLookupResolvesInflection -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `internal/ecdict/import.go`**

读 `stardict` 表（列名按真实 ECDICT SQLite：`word, phonetic, definition, translation, tag, exchange`），每行：`words` 写原形 + 各字段 + `levels`（tag 拆空格）；`lemma_index` 写 `surface=原形 → base=原形`，并从 `exchange` 解析词形（前缀 `p:`复数、`d:`过去式、`i:`现在分词、`3:`三单、`r:`比较级、`t:`最高级、`s:`其它）写 `surface=变形 → base=原形`。

- [ ] **Step 4: 实现 `internal/ecdict/lookup.go`**

`Lookup` 按接口定义实现。

- [ ] **Step 5: 跑测试确认通过**

Run: `go test ./internal/ecdict/ -v`
Expected: PASS（含「未收录返回 ok=false」用例）。

- [ ] **Step 6: 提交**

```bash
git add internal/ecdict
git commit -m "feat: ecdict import and lemmatized lookup"
```

---

### Task 3: epub 解析（unzip + container + OPF + spine + TOC）

**Files:**
- Create: `internal/epub/parse.go`
- Test: `internal/epub/parse_test.go`

**Interfaces:**
- Produces: `type Book struct { Title, Author string; Cover []byte; Chapters []Chapter }`
- Produces: `type Chapter struct { Title, HTML string }`（HTML 为该章 XHTML 原文，供 Task 4 清洗）
- Produces: `epub.Parse(path string) (*Book, error)`

- [ ] **Step 1: 写失败测试 `internal/epub/parse_test.go`**

测试内用 `archive/zip` 在内存构造一个最小合法 epub（`mimetype`、`META-INF/container.xml`、`OEBPS/content.opf`（含 spine + metadata 标题/作者）、`OEBPS/nav.xhtml` 或 NCX 目录、两章 `chapter1.xhtml`/`chapter2.xhtml`），写临时文件后 `Parse`。断言：

```go
func TestParseSpineOrder(t *testing.T) {
    b, err := epub.Parse(path)
    if err != nil { t.Fatal(err) }
    if b.Title == "" || len(b.Chapters) != 2 { t.Fatalf("got %d chapters", len(b.Chapters)) }
    if b.Chapters[0].Title == "" { t.Fatalf("first chapter missing title") }
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/epub/ -run TestParseSpineOrder -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `internal/epub/parse.go`**

`zip.OpenReader` → 读 `container.xml` 取 OPF 路径 → 解析 OPF 的 `<metadata>`（title/creator）与 `<manifest>`/`<spine>`（按 spine 顺序取 chapter 的 XHTML）→ 从 OPF 的 `<guide>` 或 `toc`/NCX 取章标题；`Cover` 取 manifest 里 cover 图片字节（找不到则 nil）。用 `encoding/xml` + `x/net/html`。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/epub/ -v`
Expected: PASS（含「非 zip / 缺 OPF 报错」用例，见 Review Focus 1）。

- [ ] **Step 5: 提交**

```bash
git add internal/epub
git commit -m "feat: epub unzip, opf/spine/toc parsing"
```

---

### Task 4: 章节清洗 + 分词 + 断句

**Files:**
- Create: `internal/annotate/tokenize.go`
- Create: `internal/annotate/sentence.go`
- Test: `internal/annotate/annotate_test.go`

**Interfaces:**
- Produces: `type Token struct { Word string; Start, End int }`（Word 为去首尾标点后的词形，Start/End 为在纯文本里的字符区间）
- Produces: `annotate.Tokenize(text string) ([]Token, []int)`（第二个返回值：每个 token 所属句子序号）
- Produces: `annotate.Sentences(text string) []string`

- [ ] **Step 1: 写失败测试 `internal/annotate/annotate_test.go`**

```go
func TestTokenizeAndSentences(t *testing.T) {
    text := "It is a truth, universally acknowledged. However little known!"
    toks, sidx := annotate.Tokenize(text)
    if len(toks) == 0 { t.Fatal("no tokens") }
    if toks[3].Word != "truth" { t.Fatalf("punct not stripped: %q", toks[3].Word) }
    sents := annotate.Sentences(text)
    if len(sents) != 2 { t.Fatalf("sentences: %d", len(sents)) }
    // 第一个 token 属句 0，最后一个属句 1
    if sidx[0] != 0 || sidx[len(sidx)-1] != 1 { t.Fatalf("sentence mapping wrong: %v", sidx) }
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/annotate/ -run TestTokenizeAndSentences -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `tokenize.go` 与 `sentence.go`**

分词按空白 + 标点切，Word 去首尾标点（保留内部撇号如 `don't`）；断句按 `.?!` + 后续大写/引号边界，处理 `Mr.`、`e.g.` 等常见缩写（至少 `Mr.`/`Mrs.`/`Dr.`/`e.g.`/`i.e.`）。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/annotate/ -v`
Expected: PASS（含缩写不误断句用例，Review Focus 3）。

- [ ] **Step 5: 提交**

```bash
git add internal/annotate
git commit -m "feat: tokenize and sentence segmentation"
```

---

### Task 5: 等级标注（产 span 包裹的章节 HTML）

**Files:**
- Create: `internal/annotate/annotate.go`
- Test: `internal/annotate/annotate_html_test.go`

**Interfaces:**
- Consumes: `annotate.Tokenize`（Task 4）、`ecdict.Lookup`（Task 2，经闭包传入）。
- Produces: `annotate.Annotate(html string, level func(word string) string) (string, error)`
  - 入参 `level` 返回该词的等级串（`gk`/`cet4`/`cet6`/`ky`/`toefl`/`ielts`/`gre`，未收录返回 `""`）。
  - 出参为 span 包裹的 HTML：每个词 `<span data-w="word" data-l="cet6" data-s="0">word</span>`，标点与空白不包。

- [ ] **Step 1: 写失败测试 `internal/annotate/annotate_html_test.go`**

```go
func TestAnnotateWrapsWords(t *testing.T) {
    level := func(w string) string { if w == "truth" { return "gk" }; return "" }
    out, err := annotate.Annotate("<p>It is a truth.</p>", level)
    if err != nil { t.Fatal(err) }
    if !strings.Contains(out, `<span data-w="truth" data-l="gk"`) { t.Fatalf("missing gk span: %s", out) }
    if !strings.Contains(out, `<span data-w="It" data-l=""`) { t.Fatalf("missing empty-level span: %s", out) }
    if strings.Contains(out, `<span data-w="."`) { t.Fatalf("punct should not be wrapped: %s", out) }
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/annotate/ -run TestAnnotateWrapsWords -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `internal/annotate/annotate.go`**

用 `x/net/html` 遍历节点，对文本节点做 `Tokenize` + `level`，重建 HTML 时把词替换为 span（保留原标签结构/图片/标题/段落）。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/annotate/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/annotate
git commit -m "feat: word-level annotation to span-wrapped html"
```

---

### Task 6: 书导入管线 + 书库服务

**Files:**
- Create: `internal/books/service.go`
- Test: `internal/books/service_test.go`

**Interfaces:**
- Consumes: `epub.Parse`（Task 3）、`annotate.Annotate`（Task 5）、`ecdict.Lookup`（Task 2）。
- Produces: `books.Import(db *sql.DB, epubPath, dataDir string) (int64, error)`
- Produces: `type BookMeta struct { ID int64; Title, Author string; HasCover bool }`
- Produces: `books.List(db *sql.DB) ([]BookMeta, error)`
- Produces: `books.Delete(db *sql.DB, id int64) error`
- Produces: `type ChapterMeta struct { Index int; Title string }`
- Produces: `books.TOC(db *sql.DB, bookID int64) ([]ChapterMeta, error)`
- Produces: `type ChapterContent struct { Title, HTML string }`
- Produces: `books.Chapter(db *sql.DB, bookID int64, idx int) (ChapterContent, error)`
- Produces: `books.Cover(db *sql.DB, bookID int64) ([]byte, error)`（读 `cover_path` 返回图片字节，无封面返回 nil）

- [ ] **Step 1: 写失败测试 `internal/books/service_test.go`**

在内存建 app 库 + 小 ECDICT 库并 `Import`，用内存构造的 epub 走 `books.Import`，断言：返回 book id、`books.List` 有一本、`TOC` 章数与 spine 一致、`Chapter(0)` 的 HTML 含 `data-l="gk"` 的 span、删除后 List 为空。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/books/ -run TestImportPipeline -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `internal/books/service.go`**

`Import` 在一个事务里：`epub.Parse` → 逐章 `annotate.Annotate`（`level` 用 `ecdict.Lookup` 的 `strings.Join(levels," ")`）→ 写 `books` + `chapters`，封面/源文件落到 `dataDir` 下；任一步失败则回滚（不留半成品，Review Focus 1）。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/books/ -v`
Expected: PASS（含「损坏 epub 回滚」用例）。

- [ ] **Step 5: 提交**

```bash
git add internal/books
git commit -m "feat: book import pipeline and library service"
```

---

### Task 7: 认证与会话（admin / reader）

**Files:**
- Create: `internal/auth/auth.go`
- Test: `internal/auth/auth_test.go`

**Interfaces:**
- Produces: `auth.HashPassword(pw string) (string, error)`、`auth.CheckPassword(hash, pw string) bool`
- Produces: `type User struct { ID int64; Username, Role string }`
- Produces: `auth.SetupAdmin(db *sql.DB, username, password string) (string, error)`（仅当 `users` 为空时成功，返回会话 token）
- Produces: `auth.Login(db *sql.DB, username, password string) (string, error)`
- Produces: `auth.CreateUser(db *sql.DB, username, password, role string) error`
- Produces: `auth.Authenticate(db *sql.DB, token string) (User, error)`

- [ ] **Step 1: 写失败测试 `internal/auth/auth_test.go`**

```go
func TestAdminSetupAndRoleIsolation(t *testing.T) {
    // SetupAdmin 成功 → Login 成功 → Authenticate 返回 role=="admin"
    // 再次 SetupAdmin 应失败（已有用户）
    // CreateUser(reader) 后 Login，Authenticate 返回 role=="reader"
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/auth/ -run TestAdminSetupAndRoleIsolation -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `internal/auth/auth.go`**

bcrypt 哈希；会话 token 用 `crypto/rand` 32 字节 hex，写 `sessions` 表，过期时间 30 天；`Authenticate` 校验未过期。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/auth/ -v`
Expected: PASS（含「错误密码 Login 失败」「过期 token Authenticate 失败」）。

- [ ] **Step 5: 提交**

```bash
git add internal/auth
git commit -m "feat: bcrypt auth and session tokens"
```

---

### Task 8: 阅读进度服务

**Files:**
- Create: `internal/progress/service.go`
- Test: `internal/progress/service_test.go`

**Interfaces:**
- Produces: `type Progress struct { ChapterIdx, SentenceIdx int; Percent float64 }`
- Produces: `progress.Get(db *sql.DB, userID, bookID int64) (Progress, error)`（无记录返回零值 + nil）
- Produces: `progress.Set(db *sql.DB, userID, bookID int64, p Progress) error`
- Produces: `progress.Clamp(p Progress, chapterCount int) Progress`

- [ ] **Step 1: 写失败测试 `internal/progress/service_test.go`**

断言：首次 `Get` 返回零值；`Set` 后 `Get` 返回相同值；`Set` 越界值（如 `ChapterIdx=9999`）时被钳制（由调用方传入的合法上限决定——本服务提供 `Clamp(p Progress, chapterCount int) Progress`）。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/progress/ -run TestSetGetAndClamp -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `internal/progress/service.go`**

UPSERT 到 `progress`；额外实现 `progress.Clamp(p Progress, chapterCount int) Progress`（越界钳到 `[0, chapterCount-1]`，句子钳到 ≥0）。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/progress/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/progress
git commit -m "feat: reading progress service"
```

---

### Task 9: 翻译（火山 TextTranslate）与 AI（DeepSeek）服务 + 缓存

**Files:**
- Create: `internal/translate/volc.go`
- Create: `internal/ai/deepseek.go`
- Test: `internal/translate/translate_test.go`
- Test: `internal/ai/ai_test.go`

**Interfaces:**
- Produces: `translate.Translate(ctx context.Context, db *sql.DB, key, sentence string) (string, error)`（先查 `cache`；未命中调火山 TextTranslate，写缓存）
- Produces: `ai.Explain(ctx context.Context, db *sql.DB, key, sentence string) (string, error)`（同上，DeepSeek）
- 二者 key 为空时返回 `ErrNotConfigured`（定义 `var ErrNotConfigured = errors.New("api key not configured")`）。

- [ ] **Step 1: 写失败测试（用 `httptest.Server` 假上游）**

`translate_test.go`：起假火山端点，断言 `Translate` 返回假响应、二次调用命中缓存（假端点请求计数仍为 1）、key 为空返回 `ErrNotConfigured`、空白/纯标点句子不触发上游且返回空译文不报错。`ai_test.go` 同法对 DeepSeek（假 `chat/completions` 端点，校验请求体含 `deepseek-flash` 与句子）。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/translate/ ./internal/ai/ -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `volc.go` 与 `deepseek.go`**

火山 TextTranslate：按火山签名鉴权调 `TextTranslate`（`SourceLanguage=en`、`TargetLanguage=zh`），解析返回译文；DeepSeek：POST `/v1/chat/completions`，`model=deepseek-flash`，用「讲句子结构与固定搭配、中文输出」的 system prompt，解析 `choices[0].message.content`。二者都先查 `cache` 表、未命中调上游并写缓存（key = `sha256(sentence)`，kind 分别 `translate`/`ai`）。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/translate/ ./internal/ai/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/translate internal/ai
git commit -m "feat: volcengine translate and deepseek explain with cache"
```

---

### Task 10: 设置服务（API Key，admin-only）

**Files:**
- Create: `internal/settings/service.go`
- Test: `internal/settings/service_test.go`

**Interfaces:**
- Produces: `settings.Get(db *sql.DB, key string) (string, bool)`
- Produces: `settings.Set(db *sql.DB, key, value string) error`
- 键名常量：`KeyDeepSeek = "deepseek_api_key"`、`KeyVolcAccess = "volc_access_key"`、`KeyVolcSecret = "volc_secret_key"`。

- [ ] **Step 1: 写失败测试**

断言 `Get` 未设返回 false；`Set` 后 `Get` 返回该值。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/settings/ -run TestGetSet -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `internal/settings/service.go`**

直接读写 `settings` 表。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/settings/ -v`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/settings
git commit -m "feat: settings service for api keys"
```

---

### Task 11: HTTP API + 静态托管 + 集成冒烟测试

**Files:**
- Create: `internal/httpapi/server.go`
- Create: `internal/httpapi/handlers.go`
- Create: `internal/httpapi/middleware.go`
- Create: `internal/httpapi/server_test.go`
- Modify: `cmd/openread/main.go`（组装 config → db → httpapi，`http.ListenAndServe`）

**Interfaces:**
- Produces: `httpapi.New(cfg config.Config, db *sql.DB) http.Handler`
- 路由（均 JSON）：
  - `POST /api/auth/setup`、`POST /api/auth/login`、`POST /api/auth/logout`、`GET /api/auth/me`
  - `GET /api/books`、`POST /api/books/import`（multipart，admin）、`DELETE /api/books/{id}`（admin）、`GET /api/books/{id}`（TOC）、`GET /api/books/{id}/chapters/{idx}`、`GET /api/books/{id}/cover`（图片字节）
  - `GET/PUT /api/books/{id}/progress`
  - `GET /api/lookup?word=possession`（返回 `WordInfo`，单击查义用）
  - `POST /api/translate`、`POST /api/explain`
  - `GET/PUT /api/admin/settings`、`GET/POST/DELETE /api/admin/users`（admin）
  - 其余路径回退到嵌入前端 `index.html`（SPA）。

- [ ] **Step 1: 写失败集成测试 `internal/httpapi/server_test.go`**

用 `httptest` + 内存库，覆盖三条关键流程：① setup→login→import（含 auth cookie）→ `GET /api/books/{id}` 返回 TOC → `GET .../chapters/0` 含 `data-l`；② reader 登录后 `GET /api/admin/settings` 返回 403、`POST /api/books/import` 返回 403；③ `POST /api/translate` 未配 Key 返回 409（`ErrNotConfigured`）。断言响应体**不含** Key 明文。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/httpapi/ -run TestIntegration -v`
Expected: FAIL。

- [ ] **Step 3: 实现 `server.go` / `handlers.go` / `middleware.go`**

`middleware.go`：从 cookie 取 token → `auth.Authenticate` → 注入 `User`；`RequireRole("admin")` 包装 admin 端点（非 admin 返回 403）。`handlers.go`：按上述路由实现，翻译/AI 从 `settings` 读 Key（为空走 `ErrNotConfigured`→409），翻译/AI 结果直接来自 Task 9 服务。`main.go`：`config.Load()` → `db.Open` → `httpapi.New` → serve。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/httpapi/ -v`
Expected: PASS。

- [ ] **Step 5: 全量测试 + 构建**

Run: `go test ./... && go build ./cmd/openread`
Expected: 全绿，产出 `openread` 二进制。

- [ ] **Step 6: 提交**

```bash
git add internal/httpapi cmd/openread
git commit -m "feat: http api, auth middleware, static serving"
```

---

## 完成定义

- `go test ./...` 全绿；`go build ./cmd/openread` 成功。
- Review Focus 的 5 类输入各有测试覆盖（Task 6/5/4、9、9、8）。
- 后端可独立运行：`./openread` 后 `curl /api/auth/setup` 建管理员、导入 epub、查 TOC/章节/进度、翻译/AI 走通（真实 Key 需另配）。

前端（Vue 3 + Vite + TS）为下一份独立计划，将在后端锁定后编写。
