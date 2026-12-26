# OpenRead 前端与后端补充 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 做出 OpenRead 的可用前端（书库、阅读器、词汇划线、查词/翻译/AI 精讲、管理页、登录页），并补齐后端六处接口。

**Architecture:** 后端先补六处小接口（新增 `preferences` 表与接口、`setup-status`、settings 清空语义、删账号保护、书库列表带进度、AI 精讲分段返回），前端再对着这些真实接口写。前端是 Vue 3 + Vite + TypeScript 单页应用，**不引 UI 框架、不引 CSS 框架、不引 epub.js**——配色全部用 CSS 变量手写 GitHub 风格。正文 HTML 由后端预处理并已净化，前端只渲染和加划线。

**Tech Stack:** Go 1.27（stdlib `net/http` + `modernc.org/sqlite`）/ Vue 3.5 `<script setup>` / Vite 8 / TypeScript 5.9 / Pinia 4 / vue-router 5 / Vitest 5 + @vue/test-utils 2.6

**Spec:** `docs/superpowers/specs/2026-12-17-openread-frontend-design.md`（绑定权威；本计划是该规格的实现，其 §1–§13 的每个决定都写进了任务）

**前置计划（已完成）:** `docs/superpowers/plans/2026-11-05-openread-backend.md` — 后端 11 个任务已实现并通过全分支审查。

---

## Global Constraints

以下约束适用于**每个任务**，不再在任务里重复：

- **Go 模块名 `openread`**；包路径 `openread/internal/...`。
- **Go 依赖拉取必须设 `GOPROXY=https://goproxy.cn`**（默认 proxy 在本环境不可达）。所有 Go 命令写成 `GOPROXY=https://goproxy.cn go test ./...`。
- **Go 版本 1.27.1**（`go.mod` 里已写死）。不要升级 Go 版本，不要新增 Go 依赖。
- **测试包命名用外部测试包**：Go 一律 `package foo_test`（现有 `internal/auth`、`internal/books` 等全是这个约定）。
- **JSON 字段名一律 snake_case**（`font_size`、`chapter_idx`…），与现有 DTO 一致。
- **API Key 永不下发前端**：`GET /api/admin/settings` 只返回掩码 `••••••••`+末 4 位；`PUT` 不回显任何值。前端代码里**不得**出现任何读取完整 Key 的路径。
- **后端返回的数组字段永远是数组，不是 `null`**。Go 里 `nil []string` 会序列化成 `null`，与前端的 `string[]` 类型不符，前端一 `.map()` 就崩。后端凡是可能为空的数组字段，都要保证序列化为 `[]`（例如 `ecdict.Lookup` 要无条件 `wi.Levels = strings.Fields(levels)`）。
- **角色只有两级**：`admin` / `reader`。`reader` 不得看到任何管理入口，**服务端必须拒绝**（前端隐藏只是体验，不是安全）。
- **正文 HTML 只用 `v-html` 渲染**，不得拼接 HTML 字符串，不得 `innerHTML +=`。
- **前端配色一律 CSS 变量**，值取自规格 §2.1 / §2.2 的表，**不得**写死字面色值；不得引入 UI 组件库或 CSS 框架。
- **字体两套**（规格 §2.3）：正文（小说内容）用衬线体 `Charter, Georgia, "Times New Roman", serif`；UI（顶栏、按钮、表单）用系统无衬线 `-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans", Helvetica, Arial, sans-serif`。两者都用 CSS 变量表达，正文容器一个、body 一个。
- **禁用项（规格 §2.5）**：渐变背景、玻璃拟态、emoji 图标、`✨ AI 精讲` 的 ✨、深浅色跟随系统自动切换。
- **npm 包版本锁定**（在 `web/package.json` 里写死，不带 `^`）：
  `vue@3.5.47`、`vue-router@5.7.2`、`pinia@4.1.1`、`vite@8.4.4`、`@vitejs/plugin-vue@6.1.1`、`typescript@5.9.3`、`vue-tsc@3.4.2`、`vitest@5.1.2`、`@vue/test-utils@2.6.0`、`jsdom@31.3.0`、`@types/node@26.6.12`。
  （`typescript` 用 **5.9.3** 不用 7.x——vue-tsc 3.4.2 对 TS 7 的支持未验证。）
- **前端目录固定在 `web/`**，构建产物输出到 `web/dist`（后端 `spaDir = "web/dist"` 相对当前工作目录，故生产部署必须从仓库根启动二进制）。
- **提交信息**以 `feat:` / `fix:` / `chore:` 开头，结尾加一行：
  `Co-Authored-By: Claude Code <noreply@anthropic.com>`
- **每个任务结束时 `GOPROXY=https://goproxy.cn go test ./...` 必须全绿**；前端任务还要 `cd web && npx vue-tsc --noEmit && npx vitest run` 全绿。

---

## Review Focus

规格暗示但**没有任何任务的测试覆盖**、且最可能真的咬到人的五类输入/状况。每一条都把测试加到拥有该代码的任务里。

1. **未登录时访问受保护的前端路由** — 用户手动输入 `/settings` 或刷新页面时，前端必须跳回登录页而不是渲染出一个空的管理界面（后端已会 401，但前端不能先闪一下管理页再报错）。
2. **`preferences` 记录不存在时的读写** — 新用户第一次登录，`preferences` 表里没有他的行。`GET` 必须返回默认值而不是报错，`PUT` 必须能凭空插入一行而不是因为"找不到行"失败。
3. **正文里 `data-l` 为空的 span** — 词不在 ECDICT 里（`data-l=""`）。这些 span **绝不能**被划线（否则整页都是线），也**绝不能**因为"找不到等级"而报错。
4. **AI 精讲返回的文本没有分段标记** — 模型不保证按 `【结构】`/`【搭配】` 输出。此时前端必须把整段显示在「句子结构」区、「固定搭配」区显示"暂无"，**不能**显示空白或把两栏都塞满同一段。
5. **`GET /api/books` 里某本书当前用户没有任何进度记录** — 新书或别人导入的书。返回的 `chapter_idx`/`sentence_idx`/`percent` 必须是 0，不能是缺失字段（前端要直接渲染进度条，缺字段会渲染出 `undefined%`）。

---

## File Structure

### 后端（Task 1–6 涉及）

| 文件 | 责任 |
|---|---|
| `internal/db/schema.sql` | 9 张表 → 加第 10 张 `preferences` |
| `internal/preferences/service.go` | **新增** — 每账号阅读偏好的读写与校验 |
| `internal/preferences/service_test.go` | **新增** |
| `internal/httpapi/handlers.go` | 加 `handleGetPreferences` / `handlePutPreferences` / `handleSetupStatus`；改 `handleGetBooks` / `handlePutSettings` / `handleDeleteUser` / `handleExplain` |
| `internal/httpapi/server.go` | 注册新路由 |
| `internal/httpapi/server_test.go` | 新接口的集成测试 |
| `internal/ai/deepseek.go` | `Explain` 改为返回分段结果 |
| `internal/ai/ai_test.go` | 分段解析测试 |

### 前端（Task 7–13）

```
web/
├── index.html            # Vite 入口，只含 <div id="app"> 和 <script type="module" src="/src/main.ts">
├── package.json          # 锁定版本，不带 ^
├── tsconfig.json         # strict: true
├── vite.config.ts        # plugin-vue + build.outDir 'dist' + server.proxy '/api' → localhost:8080
├── vitest.config.ts      # environment 'jsdom' + plugin-vue
└── src/
    ├── main.ts           # createApp + pinia + router + 全局 CSS 变量
    ├── App.vue           # <router-view> + 全局底部抽屉挂载点
    ├── router.ts         # 路由表 + 导航守卫（规格 §3 页面结构）
    ├── api/
    │   ├── types.ts      # 后端 DTO 的 TS 类型（snake_case 字段名照抄）
    │   └── client.ts     # fetch 封装：JSON、错误处理、401 → 登出
    ├── stores/
    │   ├── auth.ts       # 当前用户、登录、登出
    │   ├── prefs.ts      # 阅读偏好 + 词汇等级（从 /api/preferences 读写）
    │   └── library.ts    # 书库列表（含进度）、目录
    ├── lib/
    │   ├── levels.ts     # 等级链、包含集合展开、链序号、颜色映射
    │   ├── sentence.ts   # Range API 还原整句原文
    │   └── annotate.ts   # 给章节 DOM 上划线 / 撤划线
    ├── components/
    │   ├── TopBar.vue    # 顶栏（☰ / 标题 / Aa / 词汇）
    │   ├── SideNav.vue   # 全局导航侧边栏（书架 / 设置 / 账号管理）
    │   ├── ChapterList.vue  # 章节目录侧边栏（阅读页用）
    │   ├── BottomSheet.vue # 通用底部抽屉（点遮罩/下拉小横条关闭）
    │   ├── WordSheet.vue   # 词义抽屉
    │   ├── TranslateSheet.vue # 翻译 + AI 精讲抽屉
    │   ├── LevelPanel.vue  # 词汇等级单选面板
    │   ├── PrefsPanel.vue  # 阅读设置面板
    │   └── ProgressBar.vue # 进度条
    └── views/
        ├── LoginView.vue
        ├── SetupView.vue
        ├── LibraryView.vue
        ├── ReaderView.vue
        ├── SettingsView.vue
        └── UsersView.vue
```

---

### Task 1: `preferences` 表与 service

**Files:**
- Modify: `internal/db/schema.sql`（在文件末尾追加）
- Create: `internal/preferences/service.go`
- Test: `internal/preferences/service_test.go`

**Interfaces:**
- Consumes: 无（纯新增包）
- Produces:
  ```go
  package preferences

  // Preferences 是单个账号的阅读偏好。
  type Preferences struct {
      FontSize   int     `json:"font_size"`
      LineHeight float64 `json:"line_height"`
      ParaGap    float64 `json:"para_gap"`
      PageWidth  float64 `json:"page_width"`
      Theme      string  `json:"theme"`
      Level      string  `json:"level"`
  }

  // Default 返回新账号的默认偏好。
  func Default() Preferences

  // Get 返回 userID 的偏好；该用户还没有记录时返回 Default()，且 err 为 nil。
  func Get(db *sql.DB, userID int64) (Preferences, error)

  // Set 写入 userID 的偏好（upsert）。值不合法时返回 ErrInvalidTheme /
  // ErrInvalidLevel / ErrInvalidRange，且**不写入任何数据**。
  func Set(db *sql.DB, userID int64, p Preferences) error

  // Validate 报告 p 的值是否都在允许范围内。
  func Validate(p Preferences) error

  // Set 校验失败时返回的哨兵错误。
  var (
      ErrInvalidTheme = errors.New("invalid theme")
      ErrInvalidLevel = errors.New("invalid level")
      ErrInvalidRange = errors.New("invalid preference value out of range")
  )
  ```
  `Theme` 取值 `light` / `sepia` / `dark`；`Level` 取值 `gk` / `cet4` / `cet6` / `ky` / `toefl` / `ielts` / `gre`。

  **数值范围（规格 §3.4）**：`FontSize ∈ [14,28]`、`LineHeight ∈ [1.5,2.2]`、`ParaGap ∈ [0.5,1.5]`、`PageWidth ∈ [32,52]`。

  **为什么校验放在 service 而不是 HTTP 层**：允许值集合已经作为常量定义在本包里（`ThemeLight`…、`LevelGK`…），HTTP 层再声明一份就成了第二真相源；而且 `internal/progress.Clamp` 就是把领域裁剪放在 service 里的先例。本包未来还可能有 CLI 等其他调用方，service 级校验对所有调用方都生效。
  **为什么不用 SQLite CHECK 约束**：`db.Open` 重跑 `schema.sql` 时全是 `CREATE TABLE IF NOT EXISTS`，已存在的库**永远不会被 ALTER**，CHECK 约束只对新建的库生效。Go 级校验是唯一覆盖所有库的方式。

- [ ] **Step 1: 写失败的测试**

`internal/preferences/service_test.go`（`package preferences_test`）：

```go
func TestGetReturnsDefaultsWhenNoRow(t *testing.T) {
    db := newTestDB(t)
    uid := newUser(t, db)
    got, err := preferences.Get(db, uid)
    if err != nil {
        t.Fatal(err)
    }
    want := preferences.Default()
    if got != want {
        t.Fatalf("got %+v, want %+v", got, want)
    }
}

func TestSetThenGetRoundTrips(t *testing.T) {
    db := newTestDB(t)
    uid := newUser(t, db)
    want := preferences.Preferences{
        FontSize: 22, LineHeight: 2.0, ParaGap: 1.4,
        PageWidth: 48, Theme: "dark", Level: "cet6",
    }
    if err := preferences.Set(db, uid, want); err != nil {
        t.Fatal(err)
    }
    got, err := preferences.Get(db, uid)
    if err != nil {
        t.Fatal(err)
    }
    if got != want {
        t.Fatalf("got %+v, want %+v", got, want)
    }
}

func TestSetOverwritesPreviousRow(t *testing.T) {
    db := newTestDB(t)
    uid := newUser(t, db)
    if err := preferences.Set(db, uid, preferences.Default()); err != nil {
        t.Fatal(err)
    }
    second := preferences.Default()
    second.FontSize = 28
    if err := preferences.Set(db, uid, second); err != nil {
        t.Fatal(err)
    }
    got, _ := preferences.Get(db, uid)
    if got.FontSize != 28 {
        t.Fatalf("font size = %d, want 28", got.FontSize)
    }
}

func TestSetIsPerUser(t *testing.T) {
    conn := newAppDB(t)
    uidA := newUser(t, conn)
    uidB := newUser(t, conn)
    a := preferences.Default()
    a.FontSize = 20
    if err := preferences.Set(conn, uidA, a); err != nil {
        t.Fatal(err)
    }
    b := preferences.Default()
    b.FontSize = 14
    if err := preferences.Set(conn, uidB, b); err != nil {
        t.Fatal(err)
    }
    got1, err := preferences.Get(conn, uidA)
    if err != nil {
        t.Fatal(err)
    }
    got2, err := preferences.Get(conn, uidB)
    if err != nil {
        t.Fatal(err)
    }
    if got1.FontSize != 20 || got2.FontSize != 14 {
        t.Fatalf("users leaked prefs: %d %d", got1.FontSize, got2.FontSize)
    }
}

func TestDefaultValuesAreExact(t *testing.T) {
    // The defaults live in two places: the schema.sql DEFAULT clauses and
    // preferences.Default(). This test pins the literal values so the two
    // cannot drift apart.
    want := preferences.Preferences{
        FontSize: 17, LineHeight: 1.85, ParaGap: 1.0,
        PageWidth: 42.0, Theme: "light", Level: "cet4",
    }
    if got := preferences.Default(); got != want {
        t.Fatalf("Default() = %+v, want %+v", got, want)
    }
}

func TestSetRejectsInvalidTheme(t *testing.T) {
    conn := newAppDB(t)
    uid := newUser(t, conn)
    p := preferences.Default()
    p.Theme = "rainbow"
    err := preferences.Set(conn, uid, p)
    if !errors.Is(err, preferences.ErrInvalidTheme) {
        t.Fatalf("err = %v, want ErrInvalidTheme", err)
    }
    // The rejected value must not have been stored.
    got, err := preferences.Get(conn, uid)
    if err != nil {
        t.Fatal(err)
    }
    if got.Theme != "light" {
        t.Fatalf("theme = %q, want the default light", got.Theme)
    }
}

func TestSetRejectsInvalidLevel(t *testing.T) {
    conn := newAppDB(t)
    uid := newUser(t, conn)
    p := preferences.Default()
    p.Level = "banana"
    err := preferences.Set(conn, uid, p)
    if !errors.Is(err, preferences.ErrInvalidLevel) {
        t.Fatalf("err = %v, want ErrInvalidLevel", err)
    }
}

func TestSetRejectsOutOfRangeValues(t *testing.T) {
    conn := newAppDB(t)
    uid := newUser(t, conn)
    cases := []struct {
        name string
        mod  func(*preferences.Preferences)
    }{
        {"font size too small", func(p *preferences.Preferences) { p.FontSize = 13 }},
        {"font size too large", func(p *preferences.Preferences) { p.FontSize = 29 }},
        {"line height too small", func(p *preferences.Preferences) { p.LineHeight = 1.4 }},
        {"line height too large", func(p *preferences.Preferences) { p.LineHeight = 2.3 }},
        {"para gap too small", func(p *preferences.Preferences) { p.ParaGap = 0.4 }},
        {"para gap too large", func(p *preferences.Preferences) { p.ParaGap = 1.6 }},
        {"page width too small", func(p *preferences.Preferences) { p.PageWidth = 31 }},
        {"page width too large", func(p *preferences.Preferences) { p.PageWidth = 53 }},
    }
    for _, c := range cases {
        p := preferences.Default()
        c.mod(&p)
        err := preferences.Set(conn, uid, p)
        if !errors.Is(err, preferences.ErrInvalidRange) {
            t.Errorf("%s: err = %v, want ErrInvalidRange", c.name, err)
        }
    }
}

func TestSetAcceptsBoundaryValues(t *testing.T) {
    conn := newAppDB(t)
    uid := newUser(t, conn)
    p := preferences.Preferences{
        FontSize: 14, LineHeight: 1.5, ParaGap: 0.5,
        PageWidth: 32, Theme: "dark", Level: "gre",
    }
    if err := preferences.Set(conn, uid, p); err != nil {
        t.Fatalf("boundary values rejected: %v", err)
    }
    got, err := preferences.Get(conn, uid)
    if err != nil {
        t.Fatal(err)
    }
    if got != p {
        t.Fatalf("got %+v, want %+v", got, p)
    }
}
```

两个测试 helper 定义在**同一个文件**里（Go 跨包共享测试 helper 很麻烦，每个包自己写一份，与现有 `internal/settings/service_test.go` 的做法一致）：

```go
// userSeq makes each generated username unique within a test binary.
var userSeq atomic.Int64

// newAppDB opens a fresh application database in a temp dir.
func newAppDB(t *testing.T) *sql.DB {
    t.Helper()
    path := filepath.Join(t.TempDir(), "test.db")
    conn, err := db.Open(path)
    if err != nil {
        t.Fatal(err)
    }
    t.Cleanup(func() { conn.Close() })
    return conn
}

// newUser inserts a reader row and returns its id. The preferences table
// has a foreign key to users(id) and the database runs with foreign keys
// enforced, so a preferences row can only reference a real user.
func newUser(t *testing.T, conn *sql.DB) int64 {
    t.Helper()
    name := fmt.Sprintf("u%d", userSeq.Add(1))
    res, err := conn.Exec(`INSERT INTO users(username, password_hash, role) VALUES(?, 'x', 'reader')`, name)
    if err != nil {
        t.Fatal(err)
    }
    id, err := res.LastInsertId()
    if err != nil {
        t.Fatal(err)
    }
    return id
}
```

**注意本地变量名**：不要用 `db` 作为局部变量名——它会遮蔽 import 的 `openread/internal/db` 包。仓库里的约定是 `conn` / `newAppDB`（见 `internal/settings`、`internal/progress`）。

需要 `import "openread/internal/db"`（以及 `errors`、`fmt`、`sync/atomic`、`database/sql`、`path/filepath`）。

- [ ] **Step 2: 运行测试确认失败**

Run: `GOPROXY=https://goproxy.cn go test ./internal/preferences/`
Expected: FAIL — `package openread/internal/preferences` 不存在（编译错误）。

- [ ] **Step 3: 加表**

在 `internal/db/schema.sql` 末尾追加：

```sql
CREATE TABLE IF NOT EXISTS preferences (
  user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  font_size INTEGER NOT NULL DEFAULT 17,
  line_height REAL NOT NULL DEFAULT 1.85,
  para_gap REAL NOT NULL DEFAULT 1.0,
  page_width REAL NOT NULL DEFAULT 42.0,
  theme TEXT NOT NULL DEFAULT 'light',
  level TEXT NOT NULL DEFAULT 'cet4',
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
```

（`db.Open` 每次启动都重跑 `schema.sql`，且全部是 `CREATE TABLE IF NOT EXISTS`，所以加进 schema.sql 即自动迁移已有库。）

**注意外键**：`preferences.user_id` 有 `REFERENCES users(id) ON DELETE CASCADE`，且数据库以 `_foreign_keys=on` 打开（`internal/db/db.go` 的 `dsn`）。所以 `preferences.Set` 的 `userID` **必须是一个真实存在的用户 id**，否则 INSERT 会因外键约束失败。测试里的 `newUser` helper 就是为此存在的。

- [ ] **Step 4: 实现 service**

创建 `internal/preferences/service.go`：

```go
// Package preferences stores per-user reading preferences: font size, line
// height, paragraph gap, page width, colour theme and the selected
// vocabulary level.
package preferences

import (
    "database/sql"
    "fmt"
)

// Themes a reader can pick.
const (
    ThemeLight = "light"
    ThemeSepia = "sepia"
    ThemeDark  = "dark"
)

// Vocabulary level tags, easiest first. The frontend expands a selected
// level into the set of all easier levels.
const (
    LevelGK     = "gk"
    LevelCET4   = "cet4"
    LevelCET6   = "cet6"
    LevelKY     = "ky"
    LevelTOEFL  = "toefl"
    LevelIELTS  = "ielts"
    LevelGRE    = "gre"
)

// Preferences is one account's reading preferences.
type Preferences struct {
    FontSize   int     `json:"font_size"`
    LineHeight float64 `json:"line_height"`
    ParaGap    float64 `json:"para_gap"`
    PageWidth  float64 `json:"page_width"`
    Theme      string  `json:"theme"`
    Level      string  `json:"level"`
}

// Default returns the preferences a brand-new account starts with.
func Default() Preferences {
    return Preferences{
        FontSize:   17,
        LineHeight: 1.85,
        ParaGap:    1.0,
        PageWidth:  42.0,
        Theme:      ThemeLight,
        Level:      LevelCET4,
    }
}

// Get returns userID's preferences. A user with no stored row gets the
// defaults and a nil error.
func Get(db *sql.DB, userID int64) (Preferences, error) {
    var p Preferences
    err := db.QueryRow(`
        SELECT font_size, line_height, para_gap, page_width, theme, level
        FROM preferences WHERE user_id = ?`, userID).
        Scan(&p.FontSize, &p.LineHeight, &p.ParaGap, &p.PageWidth, &p.Theme, &p.Level)
    if err == sql.ErrNoRows {
        return Default(), nil
    }
    if err != nil {
        return Default(), fmt.Errorf("get preferences: %w", err)
    }
    return p, nil
}

// Set writes userID's preferences, inserting on first use. Values outside the
// allowed sets are rejected and nothing is written.
func Set(db *sql.DB, userID int64, p Preferences) error {
    if err := Validate(p); err != nil {
        return err
    }
    _, err := db.Exec(`
        INSERT INTO preferences(user_id, font_size, line_height, para_gap, page_width, theme, level)
        VALUES(?, ?, ?, ?, ?, ?, ?)
        ON CONFLICT(user_id) DO UPDATE SET
            font_size = excluded.font_size,
            line_height = excluded.line_height,
            para_gap = excluded.para_gap,
            page_width = excluded.page_width,
            theme = excluded.theme,
            level = excluded.level,
            updated_at = datetime('now')`,
        userID, p.FontSize, p.LineHeight, p.ParaGap, p.PageWidth, p.Theme, p.Level)
    if err != nil {
        return fmt.Errorf("set preferences: %w", err)
    }
    return nil
}

// Allowed value ranges for the numeric preferences.
const (
    MinFontSize   = 14
    MaxFontSize   = 28
    MinLineHeight = 1.5
    MaxLineHeight = 2.2
    MinParaGap    = 0.5
    MaxParaGap    = 1.5
    MinPageWidth  = 32
    MaxPageWidth  = 52
)

// Validate reports whether p's values are within the allowed sets. It returns
// ErrInvalidTheme, ErrInvalidLevel or ErrInvalidRange.
func Validate(p Preferences) error {
    switch p.Theme {
    case ThemeLight, ThemeSepia, ThemeDark:
    default:
        return fmt.Errorf("%w: %q", ErrInvalidTheme, p.Theme)
    }
    switch p.Level {
    case LevelGK, LevelCET4, LevelCET6, LevelKY, LevelTOEFL, LevelIELTS, LevelGRE:
    default:
        return fmt.Errorf("%w: %q", ErrInvalidLevel, p.Level)
    }
    if p.FontSize < MinFontSize || p.FontSize > MaxFontSize {
        return fmt.Errorf("%w: font_size %d", ErrInvalidRange, p.FontSize)
    }
    if p.LineHeight < MinLineHeight || p.LineHeight > MaxLineHeight {
        return fmt.Errorf("%w: line_height %v", ErrInvalidRange, p.LineHeight)
    }
    if p.ParaGap < MinParaGap || p.ParaGap > MaxParaGap {
        return fmt.Errorf("%w: para_gap %v", ErrInvalidRange, p.ParaGap)
    }
    if p.PageWidth < MinPageWidth || p.PageWidth > MaxPageWidth {
        return fmt.Errorf("%w: page_width %v", ErrInvalidRange, p.PageWidth)
    }
    return nil
}
```

在文件顶部加 `import "errors"` 和哨兵错误：

```go
// Sentinel errors returned when a preference value is outside its allowed set.
var (
    ErrInvalidTheme = errors.New("invalid theme")
    ErrInvalidLevel = errors.New("invalid level")
    ErrInvalidRange = errors.New("invalid preference value out of range")
)
```

- [ ] **Step 5: 运行测试确认通过**

Run: `GOPROXY=https://goproxy.cn go test ./internal/preferences/ ./internal/db/`
Expected: PASS（preferences 全部测试 + db 测试全绿）。

- [ ] **Step 6: 把新表加进 db 的表清单测试**

`internal/db/db_test.go` 的 `wantTables` 列表是 schema 自己的契约（"schema.sql 创建的每一张表"），新表必须加进去：

```go
	wantTables := []string{
		"users", "sessions", "settings", "words", "lemma_index",
		"books", "chapters", "progress", "cache", "preferences",
	}
```

- [ ] **Step 7: 提交**

```bash
git add internal/db/schema.sql internal/db/db_test.go internal/preferences/
git commit -m "feat: per-user preferences store

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 2: `preferences` HTTP 接口

**Files:**
- Modify: `internal/httpapi/server.go`（注册路由）
- Modify: `internal/httpapi/handlers.go`（加 handler）
- Test: `internal/httpapi/server_test.go`

**Interfaces:**
- Consumes: `preferences.Default()`, `preferences.Get(db, userID)`, `preferences.Set(db, userID, p)`（Task 1）
- Produces:
  - `GET /api/preferences` → 200，当前用户的完整偏好对象（无记录时返回默认值）
  - `PUT /api/preferences` → 200，更新后的完整偏好对象
  - 两者的 JSON 字段名：snake_case，与 `preferences.Preferences` 的 struct tag 一致；**不含** `updated_at`。

- [ ] **Step 1: 写失败的测试**

在 `internal/httpapi/server_test.go` 追加（沿用该文件已有的 helper，例如建库/登录/发请求的函数——先读该文件确认现有 helper 名字再用）：

```go
func TestPreferencesGetReturnsDefaultsForNewUser(t *testing.T) {
    // 登录一个新 reader，GET /api/preferences
    // 期望 200，且 font_size == 17、theme == "light"、level == "cet4"
}

func TestPreferencesPutThenGet(t *testing.T) {
    // PUT /api/preferences  body {"font_size":24,"theme":"dark"}
    // 期望 200 且返回 font_size 24、theme dark
    // 再 GET，期望同样值
}

func TestPreferencesPutPartialOnlyChangesGivenFields(t *testing.T) {
    // 先 PUT {"font_size":24}
    // 再 PUT {"theme":"sepia"}
    // GET 期望 font_size 仍是 24，theme 是 sepia
}

func TestPreferencesRequiresLogin(t *testing.T) {
    // 不带 cookie GET /api/preferences → 401
}

func TestPreferencesPutRejectsInvalidValues(t *testing.T) {
    // PUT {"level":"banana"} → 400
    // PUT {"theme":"rainbow"} → 400
    // PUT {"font_size":999} → 400
    // 每个用例之后 GET，确认旧值没被改坏（仍是默认值）
}
```

**`PUT` 的部分更新语义（重要）**：请求体里**没出现**的字段保持原值不变；出现的字段被覆盖。实现方式：先 `Get` 现有值，再按请求体里出现的字段覆盖，最后 `Set`。

为了区分"字段没出现"和"字段显式传了零值"，请求体用 `map[string]json.RawMessage` 或指针字段。**用指针字段**：

```go
type preferencesPatch struct {
    FontSize   *int     `json:"font_size"`
    LineHeight *float64 `json:"line_height"`
    ParaGap    *float64 `json:"para_gap"`
    PageWidth  *float64 `json:"page_width"`
    Theme      *string  `json:"theme"`
    Level      *string  `json:"level"`
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `GOPROXY=https://goproxy.cn go test ./internal/httpapi/ -run TestPreferences`
Expected: FAIL — 路由未注册，返回 404。

- [ ] **Step 3: 实现 handler**

在 `internal/httpapi/handlers.go` 加：

```go
func (s *server) handleGetPreferences(w http.ResponseWriter, r *http.Request) {
    u, ok := requireUser(w, r)
    if !ok {
        return
    }
    p, err := preferences.Get(s.db, u.ID)
    if err != nil {
        writeError(w, http.StatusInternalServerError, "read preferences failed")
        return
    }
    writeJSON(w, http.StatusOK, p)
}

func (s *server) handlePutPreferences(w http.ResponseWriter, r *http.Request) {
    u, ok := requireUser(w, r)
    if !ok {
        return
    }
    var patch preferencesPatch
    if err := decodeJSON(w, r, &patch); err != nil {
        writeError(w, http.StatusBadRequest, "invalid request body")
        return
    }
    p, err := preferences.Get(s.db, u.ID)
    if err != nil {
        writeError(w, http.StatusInternalServerError, "read preferences failed")
        return
    }
    if patch.FontSize != nil {
        p.FontSize = *patch.FontSize
    }
    if patch.LineHeight != nil {
        p.LineHeight = *patch.LineHeight
    }
    if patch.ParaGap != nil {
        p.ParaGap = *patch.ParaGap
    }
    if patch.PageWidth != nil {
        p.PageWidth = *patch.PageWidth
    }
    if patch.Theme != nil {
        p.Theme = *patch.Theme
    }
    if patch.Level != nil {
        p.Level = *patch.Level
    }
    if err := preferences.Set(s.db, u.ID, p); err != nil {
        // The service validates the allowed sets and ranges. A rejected value
        // must not poison the stored row, so report it as a bad request.
        if errors.Is(err, preferences.ErrInvalidTheme) ||
            errors.Is(err, preferences.ErrInvalidLevel) ||
            errors.Is(err, preferences.ErrInvalidRange) {
            writeError(w, http.StatusBadRequest, "invalid preference value")
            return
        }
        writeError(w, http.StatusInternalServerError, "save preferences failed")
        return
    }
    writeJSON(w, http.StatusOK, p)
}
```

**校验放在 service 层**（Task 1 的 `preferences.Set` 内部调 `preferences.Validate`），所以这里只需把三个哨兵错误映射成 400：

在 `internal/httpapi/server.go` 的路由表里，`mux.HandleFunc("GET /api/preferences", s.handleGetPreferences)` 和 `mux.HandleFunc("PUT /api/preferences", s.handlePutPreferences)` 加在 `mux.HandleFunc("GET /api/lookup", ...)` 之前。

需要 `import "openread/internal/preferences"`。

- [ ] **Step 4: 运行测试确认通过**

Run: `GOPROXY=https://goproxy.cn go test ./internal/httpapi/`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/httpapi/
git commit -m "feat: preferences read and update endpoints

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 3: `setup-status` 接口

**Files:**
- Modify: `internal/httpapi/server.go`
- Modify: `internal/httpapi/handlers.go`
- Test: `internal/httpapi/server_test.go`

**Interfaces:**
- Consumes: 无
- Produces: `GET /api/auth/setup-status` → 200 `{"needs_setup": true|false}`，**无需登录**。

语义：**`needs_setup` 为 true ⟺ `users` 表完全为空**。这与 `auth.SetupAdmin` 的实际行为一致（`internal/auth/auth.go:49` 数的是所有用户，不是管理员数）。真实部署里"有读者但没管理员"不可达——管理员删自己/删最后一个管理员会被 Task 5 拦住。

- [ ] **Step 1: 写失败的测试**

```go
func TestSetupStatusOnEmptyDatabase(t *testing.T) {
    // 空库 GET /api/auth/setup-status → 200，needs_setup == true
}

func TestSetupStatusAfterAdminCreated(t *testing.T) {
    // 创建管理员后 GET → 200，needs_setup == false
}

func TestSetupStatusNeedsNoLogin(t *testing.T) {
    // 空库、不带 cookie GET → 200（不是 401）
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `GOPROXY=https://goproxy.cn go test ./internal/httpapi/ -run TestSetupStatus`
Expected: FAIL — 404。

- [ ] **Step 3: 实现**

`internal/httpapi/handlers.go` 加：

```go
// handleSetupStatus reports whether the deployment still needs its first
// administrator. It requires no login: the frontend asks it before showing
// either the setup or the login page.
func (s *server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
    var count int
    if err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
        writeError(w, http.StatusInternalServerError, "check setup status failed")
        return
    }
    writeJSON(w, http.StatusOK, map[string]bool{"needs_setup": count == 0})
}
```

`internal/httpapi/server.go` 加路由（放在 `POST /api/auth/setup` 旁边）：
`mux.HandleFunc("GET /api/auth/setup-status", s.handleSetupStatus)`

- [ ] **Step 4: 运行测试确认通过**

Run: `GOPROXY=https://goproxy.cn go test ./internal/httpapi/`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/httpapi/
git commit -m "feat: setup status endpoint for first-run detection

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 4: settings 支持清空 + 删账号保护

**Files:**
- Modify: `internal/httpapi/handlers.go`
- Test: `internal/httpapi/server_test.go`

**Interfaces:**
- Consumes: 现有 `settings.Get` / `settings.Set`（`internal/settings`），现有 `requireAdmin`
- Produces:
  - `PUT /api/admin/settings` 的新语义：请求体 `map[string]*string`，值为 `nil`（JSON `null`）表示"不修改"，值为 `""` 表示"清除该 Key"。其余行为不变（仍然不回显任何值）。
  - `DELETE /api/admin/users/{id}` 新增两个 400 守卫：不能删除自己；不能删除最后一个管理员。

- [ ] **Step 1: 写失败的测试**

```go
func TestPutSettingsCanClearAKey(t *testing.T) {
    // 管理员 PUT {"deepseek_api_key":"sk-secret"}
    // 再 PUT {"deepseek_api_key":""}
    // GET /api/admin/settings → deepseek_api_key 为 ""（不是掩码）
}

func TestPutSettingsOmittedKeyIsUnchanged(t *testing.T) {
    // PUT {"deepseek_api_key":"sk-secret"}
    // 再 PUT {"volc_access_key":"ak"}（不含 deepseek）
    // GET → deepseek_api_key 仍是 sk-secret 的掩码（末4位不变）
}

func TestPutSettingsNullValueIsUnchanged(t *testing.T) {
    // PUT {"deepseek_api_key":"sk-secret"}
    // 再 PUT {"deepseek_api_key":null}
    // GET → 仍是掩码（null = 不修改）
}

func TestDeleteUserCannotDeleteSelf(t *testing.T) {
    // 管理员 DELETE 自己的 id → 400，账号仍在
}

func TestDeleteUserCannotDeleteLastAdmin(t *testing.T) {
    // 只有一个 admin 时，DELETE 另一个 admin → 400
    // （库里需有 admin + reader，删 reader 应成功，删 admin 应 400）
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `GOPROXY=https://goproxy.cn go test ./internal/httpapi/ -run "TestPutSettings|TestDeleteUser"`
Expected: FAIL — 现有行为不满足（空值被忽略、无删除守卫）。

- [ ] **Step 3: 改 `handlePutSettings`**

把现有的：

```go
	var req map[string]string
	...
	for _, k := range settingKeys {
		if v := req[k]; v != "" {
			if err := settings.Set(s.db, k, v); err != nil {
```

改成：

```go
	var req map[string]*string
	...
	for _, k := range settingKeys {
		v, ok := req[k]
		if !ok || v == nil {
			// The key was not mentioned (or explicitly null): leave it alone.
			continue
		}
		if err := settings.Set(s.db, k, *v); err != nil {
			writeError(w, http.StatusInternalServerError, "save setting failed")
			return
		}
	}
```

**注意**：清空后 `settings.Get` 返回 `""`，`maskSecret("")` 返回 `""`（不是掩码），且 `translate`/`ai` 会判定为 `ErrNotConfigured`（未配置）。这三处语义自洽，不要额外加逻辑。

- [ ] **Step 4: 改 `handleDeleteUser`**

在 `handleDeleteUser` 里，`id` 解析之后、执行 `DELETE` 之前插入：

```go
	if id == u.ID {
		writeError(w, http.StatusBadRequest, "cannot delete your own account")
		return
	}
	var admins int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&admins); err != nil {
		writeError(w, http.StatusInternalServerError, "count admins failed")
		return
	}
	var targetRole string
	if err := s.db.QueryRow(`SELECT role FROM users WHERE id = ?`, id).Scan(&targetRole); err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if targetRole == "admin" && admins <= 1 {
		writeError(w, http.StatusBadRequest, "cannot delete the last administrator")
		return
	}
```

（`u` 来自 `requireAdmin`，已有。）

- [ ] **Step 5: 运行测试确认通过**

Run: `GOPROXY=https://goproxy.cn go test ./internal/httpapi/`
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/httpapi/
git commit -m "feat: allow clearing settings keys and guard destructive user deletes

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 5: `GET /api/books` 返回当前用户进度

**Files:**
- Modify: `internal/httpapi/handlers.go`
- Test: `internal/httpapi/server_test.go`

**Interfaces:**
- Consumes: 现有 `books.List(db)`、`progress.Get(db, userID, bookID)`
- Produces: `GET /api/books` 的每项多三个字段：`chapter_idx`（int）、`sentence_idx`（int）、`percent`（float64）。**用户没有进度记录时三个字段都是 0**，不是缺失。

实现方式：`books.List` 之后，对每本书调 `progress.Get(s.db, u.ID, book.ID)`。书库规模是"用户和几个朋友共用"的量级（几十本），N 次查询完全可接受，**不要**为此写 JOIN 或新 service 方法——保持 `books` 包不知道 `progress` 包的存在。

- [ ] **Step 1: 写失败的测试**

```go
func TestListBooksIncludesUserProgress(t *testing.T) {
    // 导入一本书，为用户写入 progress（chapter 2, sentence 30, percent 42.5）
    // GET /api/books → 第一项的 chapter_idx==2、sentence_idx==30、percent==42.5
}

func TestListBooksProgressIsZeroWhenNone(t *testing.T) {
    // 导入一本书但不写 progress
    // GET /api/books → chapter_idx==0、sentence_idx==0、percent==0
    // （并且这三个字段必须存在，不能是 null/缺失）
}

func TestListBooksProgressIsPerUser(t *testing.T) {
    // 用户 A 读了 50%，用户 B 没读
    // 两个用户各自 GET /api/books → 各自看到自己的进度
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `GOPROXY=https://goproxy.cn go test ./internal/httpapi/ -run TestListBooks`
Expected: FAIL — 返回里没有进度字段。

- [ ] **Step 3: 实现**

`internal/httpapi/handlers.go` 里加 DTO 字段并改 handler：

```go
type bookMetaDTO struct {
	ID          int64   `json:"id"`
	Title       string  `json:"title"`
	Author      string  `json:"author"`
	HasCover    bool    `json:"has_cover"`
	ChapterIdx  int     `json:"chapter_idx"`
	SentenceIdx int     `json:"sentence_idx"`
	Percent     float64 `json:"percent"`
}
```

`handleListBooks` 改为：

```go
func (s *server) handleListBooks(w http.ResponseWriter, r *http.Request) {
	u, ok := requireUser(w, r)
	if !ok {
		return
	}
	metas, err := books.List(s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "list books failed")
		return
	}
	out := make([]bookMetaDTO, len(metas))
	for i, m := range metas {
		out[i] = bookMetaDTO{
			ID: m.ID, Title: m.Title, Author: m.Author, HasCover: m.HasCover,
		}
		p, err := progress.Get(s.db, u.ID, m.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "read progress failed")
			return
		}
		out[i].ChapterIdx = p.ChapterIdx
		out[i].SentenceIdx = p.SentenceIdx
		out[i].Percent = p.Percent
	}
	writeJSON(w, http.StatusOK, out)
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `GOPROXY=https://goproxy.cn go test ./internal/httpapi/`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/httpapi/
git commit -m "feat: book list includes the caller's reading progress

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 6: AI 精讲分段返回

**Files:**
- Modify: `internal/ai/deepseek.go`
- Test: `internal/ai/ai_test.go`

**Interfaces:**
- Consumes: 现有 `ai.Explain(ctx, db, key, sentence)` 的缓存机制与 `ai.ErrNotConfigured`
- Produces:
  ```go
  // Explanation is a grammar explanation split into its two parts.
  type Explanation struct {
      Structure    string `json:"structure"`
      Collocations string `json:"collocations"`
  }

  // Explain returns the Chinese grammar explanation of sentence, consulting
  // the cache before calling DeepSeek.
  func Explain(ctx context.Context, db *sql.DB, key, sentence string) (Explanation, error)
  ```
  `POST /api/explain` 的响应体改为 `{"structure": "...", "collocations": "..."}`（**替换**原来的 `{"explanation": "..."}`，不是新增字段——前端还没上线，没有兼容负担）。

- [ ] **Step 1: 写失败的测试**

在 `internal/ai/ai_test.go` 追加（沿用该文件已有的 fake server helper）：

```go
func TestExplainSplitsMarkedResponse(t *testing.T) {
    // fake server 返回 "【结构】这是主语从句。\n【搭配】in possession of 占有"
    // Explain → Structure == "这是主语从句。"，Collocations == "in possession of 占有"
}

func TestExplainUnmarkedResponseGoesToStructure(t *testing.T) {
    // fake server 返回 "这是一段没有标记的解释。"
    // Explain → Structure == 全文，Collocations == ""
}

func TestExplainOnlyStructureMarker(t *testing.T) {
    // fake server 返回 "【结构】只有结构。"
    // Explain → Structure == "只有结构。"，Collocations == ""
}

func TestExplainCachedResultIsSplit(t *testing.T) {
    // 第一次调用后缓存里存的是**原始整段**（带标记）还是切好的？
    // 决定：缓存里存**原始整段**，切分每次都做。
    // 测法：第一次调用 → fake server 计数 1；再调一次 → 计数仍为 1；
    // 且两次返回的 Structure/Collocations 相同。
}
```

**缓存里存什么（重要决定）**：缓存存**模型的原始整段输出**（带标记），切分在每次返回前做。这样改了切分规则时，旧的缓存条目仍然能被正确切分，不用清缓存。

- [ ] **Step 2: 运行测试确认失败**

Run: `GOPROXY=https://goproxy.cn go test ./internal/ai/ -run TestExplain`
Expected: FAIL — `Explain` 的签名和 `Explanation` 类型都还不存在。

- [ ] **Step 3: 实现**

`internal/ai/deepseek.go`：

1. 加类型：
```go
// Explanation is a grammar explanation split into its two parts. When the
// model does not use the section markers, everything lands in Structure and
// Collocations is empty.
type Explanation struct {
	Structure    string `json:"structure"`
	Collocations string `json:"collocations"`
}
```

2. 改 system prompt，要求固定标记：
```go
const systemPrompt = "你是一名英语语法老师。请用中文解释下面英文句子的句子结构和固定搭配。\n" +
	"严格按以下格式输出，不要有多余内容：\n" +
	"【结构】<句子结构讲解>\n" +
	"【搭配】<固定搭配讲解>"
```

3. `Explain` 的签名改成返回 `(Explanation, error)`，缓存写入改为存**原始整段**：
```go
func Explain(ctx context.Context, db *sql.DB, key, sentence string) (Explanation, error) {
	if key == "" {
		return Explanation{}, ErrNotConfigured
	}
	if blank(sentence) {
		return Explanation{}, nil
	}

	cacheKey := sha256Hex(sentence)
	if cached, ok, err := cacheGet(db, "ai", cacheKey); err != nil {
		return Explanation{}, err
	} else if ok {
		return splitExplanation(cached), nil
	}

	raw, err := callDeepSeek(ctx, key, sentence)
	if err != nil {
		return Explanation{}, err
	}
	cachePut(db, "ai", cacheKey, raw)
	return splitExplanation(raw), nil
}
```

4. `callDeepSeek` 的返回类型从 `string` 改成 `string`（不变），但**内部不改**——它已经返回 `parsed.Choices[0].Message.Content`，那就是要缓存的原始整段。

5. 加切分函数（**注意：结构段的结束位置是 `cIdx`，不能一路取到结尾，否则会把 `【搭配】` 标记混进结构段**）：

```go
// Section markers the model is asked to emit.
const (
	structureMarker    = "【结构】"
	collocationsMarker = "【搭配】"
)

// splitExplanation splits a raw model response into its two sections. A
// response without markers is returned entirely as Structure; a response with
// only one marker leaves the other section empty.
func splitExplanation(raw string) Explanation {
	sIdx := strings.Index(raw, structureMarker)
	cIdx := strings.Index(raw, collocationsMarker)
	if sIdx < 0 && cIdx < 0 {
		return Explanation{Structure: strings.TrimSpace(raw)}
	}
	if sIdx < 0 {
		return Explanation{Collocations: strings.TrimSpace(raw[cIdx+len(collocationsMarker):])}
	}
	if cIdx <= sIdx {
		return Explanation{Structure: strings.TrimSpace(raw[sIdx+len(structureMarker):])}
	}
	return Explanation{
		Structure:    strings.TrimSpace(raw[sIdx+len(structureMarker) : cIdx]),
		Collocations: strings.TrimSpace(raw[cIdx+len(collocationsMarker):]),
	}
}
```

6. `internal/httpapi/handlers.go` 的 `handleExplain` 改成：
```go
	result, err := ai.Explain(r.Context(), s.db, key, req.Sentence)
	if err != nil {
		if errors.Is(err, ai.ErrNotConfigured) {
			writeError(w, http.StatusConflict, "explanation not configured")
			return
		}
		writeError(w, http.StatusBadGateway, "explanation failed")
		return
	}
	writeJSON(w, http.StatusOK, result)
```

- [ ] **Step 4: 运行测试确认通过**

Run: `GOPROXY=https://goproxy.cn go test ./internal/ai/ ./internal/httpapi/`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/ai/ internal/httpapi/
git commit -m "feat: split grammar explanations into structure and collocations

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 7: 前端脚手架与 API 客户端

**Files:**
- Create: `web/package.json`、`web/tsconfig.json`、`web/vite.config.ts`、`web/vitest.config.ts`、`web/index.html`
- Create: `web/src/main.ts`、`web/src/App.vue`、`web/src/api/types.ts`、`web/src/api/client.ts`
- Test: `web/src/api/client.test.ts`

**Interfaces:**
- Consumes: 后端 Task 2/3/5/6 的接口
- Produces:
  - `web/src/api/types.ts` 导出 TS 类型，字段名与后端 JSON **完全一致**（snake_case）：
    ```ts
    export interface User { id: number; username: string; role: 'admin' | 'reader' }
    export interface BookMeta {
      id: number; title: string; author: string; has_cover: boolean
      chapter_idx: number; sentence_idx: number; percent: number
    }
    export interface ChapterMeta { index: number; title: string }
    export interface ChapterContent { title: string; html: string }
    export interface Progress { chapter_idx: number; sentence_idx: number; percent: number }
    export interface WordInfo {
      word: string; phonetic: string; definition: string
      translation: string; levels: string[]
    }
    export interface Preferences {
      font_size: number; line_height: number; para_gap: number
      page_width: number; theme: 'light' | 'sepia' | 'dark'
      level: 'gk' | 'cet4' | 'cet6' | 'ky' | 'toefl' | 'ielts' | 'gre'
    }
    export interface Explanation { structure: string; collocations: string }
    ```
  - `web/src/api/client.ts` 导出一个 `api` 对象，每个方法对应一个接口：
    ```ts
    export const api = {
      setupStatus: () => request<{ needs_setup: boolean }>('GET', '/api/auth/setup-status'),
      setup: (username: string, password: string) => request<{ ok: boolean }>('POST', '/api/auth/setup', { username, password }),
      login: (username: string, password: string) => request<{ ok: boolean }>('POST', '/api/auth/login', { username, password }),
      logout: () => request<{ ok: boolean }>('POST', '/api/auth/logout'),
      me: () => request<User>('GET', '/api/auth/me'),
      books: () => request<BookMeta[]>('GET', '/api/books'),
      importBook: (file: File) => request<{ id: number }>('POST', '/api/books/import', file),
      deleteBook: (id: number) => request<{ ok: boolean }>('DELETE', `/api/books/${id}`),
      toc: (bookId: number) => request<ChapterMeta[]>('GET', `/api/books/${bookId}`),
      chapter: (bookId: number, idx: number) => request<ChapterContent>('GET', `/api/books/${bookId}/chapters/${idx}`),
      coverUrl: (bookId: number) => `/api/books/${bookId}/cover`,
      getProgress: (bookId: number) => request<Progress>('GET', `/api/books/${bookId}/progress`),
      putProgress: (bookId: number, p: Progress) => request<Progress>('PUT', `/api/books/${bookId}/progress`, p),
      lookup: (word: string) => request<WordInfo>('GET', `/api/lookup?word=${encodeURIComponent(word)}`),
      translate: (sentence: string) => request<{ translation: string }>('POST', '/api/translate', { sentence }),
      explain: (sentence: string) => request<Explanation>('POST', '/api/explain', { sentence }),
      getPreferences: () => request<Preferences>('GET', '/api/preferences'),
      putPreferences: (patch: Partial<Preferences>) => request<Preferences>('PUT', '/api/preferences', patch),
      getSettings: () => request<Record<string, string>>('GET', '/api/admin/settings'),
      putSettings: (patch: Record<string, string | null>) => request<{ ok: boolean }>('PUT', '/api/admin/settings', patch),
      listUsers: () => request<User[]>('GET', '/api/admin/users'),
      createUser: (username: string, password: string, role: 'admin' | 'reader') => request<{ ok: boolean }>('POST', '/api/admin/users', { username, password, role }),
      deleteUser: (id: number) => request<{ ok: boolean }>('DELETE', `/api/admin/users/${id}`),
    }
    ```
  - `request` 的错误处理：非 2xx 抛一个 `ApiError`，带 `status` 和 `message`（后端返回体里的 `error` 字段）。**401 时额外触发一个全局回调**（登出并跳登录页）。

- [ ] **Step 1: 写失败的测试**

`web/src/api/client.test.ts`：

```ts
import { describe, it, expect, vi, afterEach } from 'vitest'
import { ApiError, request } from './client'

describe('request', () => {
  afterEach(() => { vi.unstubAllGlobals() })

  it('throws ApiError with status and message on non-2xx', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({ error: 'word not found' }), { status: 404, headers: { 'Content-Type': 'application/json' } })))
    await expect(request('GET', '/api/lookup?word=zzz')).rejects.toMatchObject({
      status: 404, message: 'word not found',
    })
  })

  it('sends JSON body with content-type header', async () => {
    const spy = vi.fn(async () => new Response('{"ok":true}', { status: 200 }))
    vi.stubGlobal('fetch', spy)
    await request('POST', '/api/translate', { sentence: 'hi' })
    const [, init] = spy.mock.calls[0] as any
    expect(init.method).toBe('POST')
    expect(init.body).toBe(JSON.stringify({ sentence: 'hi' }))
    expect(init.headers['Content-Type']).toBe('application/json')
    expect(init.credentials).toBe('same-origin')
  })

  it('does not send a body on GET', async () => {
    const spy = vi.fn(async () => new Response('[]', { status: 200 }))
    vi.stubGlobal('fetch', spy)
    await request('GET', '/api/books')
    const [, init] = spy.mock.calls[0] as any
    expect(init.body).toBeUndefined()
  })
})
```

- [ ] **Step 2: 装依赖并确认测试失败**

```bash
cd web
npm install
npx vitest run
```
Expected: FAIL — `client.ts` 不存在。

（`npm install` 用默认 registry 即可，本环境可达。若 `npm install` 因网络失败，设 `npm config set registry https://registry.npmmirror.com` 后重试。）

- [ ] **Step 3: 写配置文件**

`web/package.json`：
```json
{
  "name": "openread-web",
  "private": true,
  "version": "0.1.0",
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build",
    "preview": "vite preview",
    "test": "vitest run",
    "typecheck": "vue-tsc --noEmit"
  },
  "dependencies": {
    "pinia": "4.1.1",
    "vue": "3.5.47",
    "vue-router": "5.7.2"
  },
  "devDependencies": {
    "@types/node": "26.6.12",
    "@vitejs/plugin-vue": "6.1.1",
    "@vue/test-utils": "2.6.0",
    "jsdom": "31.3.0",
    "typescript": "5.9.3",
    "vite": "8.4.4",
    "vitest": "5.1.2",
    "vue-tsc": "3.4.2"
  }
}
```

`web/vite.config.ts`：
```ts
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  build: { outDir: 'dist', emptyOutDir: true },
  server: {
    proxy: { '/api': 'http://127.0.0.1:8080' },
  },
})
```

`web/vitest.config.ts`：
```ts
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  test: { environment: 'jsdom', globals: true },
})
```

`web/tsconfig.json`：
```json
{
  "compilerOptions": {
    "target": "ES2022",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "strict": true,
    "jsx": "preserve",
    "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "types": ["vite/client", "node"],
    "skipLibCheck": true,
    "noEmit": true,
    "isolatedModules": true,
    "verbatimModuleSyntax": true
  },
  "include": ["src/**/*.ts", "src/**/*.vue", "vite.config.ts", "vitest.config.ts"]
}
```

`web/index.html`：
```html
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover" />
  <title>OpenRead</title>
</head>
<body>
  <div id="app"></div>
  <script type="module" src="/src/main.ts"></script>
</body>
</html>
```

- [ ] **Step 4: 实现 API 客户端**

`web/src/api/client.ts`：

```ts
export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message)
    this.name = 'ApiError'
  }
}

type Body = Record<string, unknown> | File | undefined

let onUnauthorized: (() => void) | null = null

/** Registers the callback invoked when the server answers 401. */
export function setUnauthorizedHandler(fn: () => void): void {
  onUnauthorized = fn
}

export async function request<T>(method: string, path: string, body?: Body): Promise<T> {
  const init: RequestInit = { method, credentials: 'same-origin' }
  if (body instanceof File) {
    const form = new FormData()
    form.append('file', body)
    init.body = form
  } else if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' }
    init.body = JSON.stringify(body)
  }

  const res = await fetch(path, init)
  if (res.status === 401 && onUnauthorized) onUnauthorized()

  const text = await res.text()
  let parsed: unknown = undefined
  if (text) {
    try { parsed = JSON.parse(text) } catch { parsed = undefined }
  }

  if (!res.ok) {
    const message =
      parsed && typeof parsed === 'object' && 'error' in parsed
        ? String((parsed as { error: unknown }).error)
        : `request failed (${res.status})`
    throw new ApiError(res.status, message)
  }
  return parsed as T
}
```

`web/src/api/types.ts`：把上面 Interfaces 段的类型原样写进去。

`web/src/api/client.ts` 底部再导出 `api` 对象（方法定义见 Interfaces 段）。

- [ ] **Step 5: 实现入口**

`web/src/main.ts`：
```ts
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import { router } from './router'

createApp(App).use(createPinia()).use(router).mount('#app')
```

`web/src/App.vue`：
```vue
<script setup lang="ts">
</script>

<template>
  <router-view />
</template>
```

`web/src/router.ts`（先放一个最小版本，Task 8 会扩展）：
```ts
import { createRouter, createWebHistory } from 'vue-router'

export const router = createRouter({
  history: createWebHistory(),
  routes: [],
})
```

- [ ] **Step 6: 运行测试与类型检查**

```bash
cd web
npx vitest run
npx vue-tsc --noEmit
```
Expected: PASS / 无类型错误。

- [ ] **Step 7: 提交**

```bash
git add web/
git commit -m "feat: frontend scaffold and api client

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 8: 登录、创建管理员与路由守卫

**Files:**
- Create: `web/src/stores/auth.ts`、`web/src/views/LoginView.vue`、`web/src/views/SetupView.vue`
- Modify: `web/src/router.ts`、`web/src/App.vue`
- Test: `web/src/stores/auth.test.ts`、`web/src/views/LoginView.test.ts`

**Interfaces:**
- Consumes: `api.setupStatus`、`api.setup`、`api.login`、`api.logout`、`api.me`（Task 7）
- Produces:
  - `useAuthStore()`：状态 `user: User | null`、`checked: boolean`；方法 `bootstrap()`、`login(u,p)`、`setup(u,p)`、`logout()`。
  - 路由表（规格 §3）——**渐进注册**：每个视图在它被创建的那个任务里注册自己的路由，这样每个任务结束时 `vue-tsc` 都是绿的。
    | 路由 | 视图 | 权限 | 注册于 |
    |---|---|---|---|
    | `/login` | LoginView | 免登录 | Task 8 |
    | `/setup` | SetupView | 免登录 | Task 8 |
    | `/` | LibraryView | 需登录 | Task 9 |
    | `/book/:id` | ReaderView | 需登录 | Task 11 |
    | `/settings` | SettingsView | 需登录 + admin | Task 14 |
    | `/users` | UsersView | 需登录 + admin | Task 14 |
  - 导航守卫（规格 Review Focus 第 1 条）：未登录访问受保护路由 → 跳 `/login`，**不能先渲染目标页再报错**。非 admin 访问 `/settings` `/users` → 跳 `/`。

- [ ] **Step 1: 写失败的测试**

`web/src/stores/auth.test.ts`：
```ts
it('bootstrap marks needs_setup when the server has no users', async () => { ... })
it('bootstrap loads the current user when a session cookie is valid', async () => { ... })
it('login stores the user', async () => { ... })
it('logout clears the user', async () => { ... })
```

`web/src/views/LoginView.test.ts`（用 `@vue/test-utils` + `mount`，mock 掉 `api`）：
```ts
it('shows the error message when login fails', async () => { ... })
it('does not navigate when login fails', async () => { ... })
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npx vitest run`
Expected: FAIL — 文件不存在。

- [ ] **Step 3: 实现 auth store**

`web/src/stores/auth.ts`：
```ts
import { defineStore } from 'pinia'
import { api, setUnauthorizedHandler } from '../api/client'
import type { User } from '../api/types'

export const useAuthStore = defineStore('auth', {
  state: () => ({
    user: null as User | null,
    checked: false,
    needsSetup: false,
  }),
  actions: {
    async bootstrap() {
      try {
        const status = await api.setupStatus()
        this.needsSetup = status.needs_setup
        if (status.needs_setup) {
          this.checked = true
          return
        }
      } catch {
        this.needsSetup = false
      }
      try {
        this.user = await api.me()
      } catch {
        this.user = null
      }
      this.checked = true
    },
    async login(username: string, password: string) {
      await api.login(username, password)
      this.user = await api.me()
    },
    async setup(username: string, password: string) {
      await api.setup(username, password)
      this.user = await api.me()
      this.needsSetup = false
    },
    async logout() {
      try { await api.logout() } catch { /* ignore */ }
      this.user = null
    },
  },
})
```

在 `main.ts` 里注册 401 回调：
```ts
import { setUnauthorizedHandler } from './api/client'
import { useAuthStore } from './stores/auth'

const auth = useAuthStore()
setUnauthorizedHandler(() => {
  auth.user = null
})
```

- [ ] **Step 4: 实现登录页与创建管理员页**

`web/src/views/LoginView.vue` 与 `web/src/views/SetupView.vue`：GitHub 风格的居中卡片（规格 §3.6 的文案与布局）。表单字段用 `<input>` + `<label>`，提交时调 store 的方法，失败时显示后端返回的 `message`。

登录页底部**不放**"创建管理员"链接——是否需要创建由 `needs_setup` 决定，路由守卫负责跳转。

- [ ] **Step 5: 实现路由与守卫**

`web/src/router.ts`：
```ts
import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from './stores/auth'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', name: 'login', component: () => import('./views/LoginView.vue'), meta: { public: true } },
    { path: '/setup', name: 'setup', component: () => import('./views/SetupView.vue'), meta: { public: true } },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (!auth.checked) await auth.bootstrap()

  if (auth.needsSetup && to.name !== 'setup') return { name: 'setup' }
  if (to.meta.public) return true
  if (!auth.user) return { name: 'login' }
  if (to.meta.admin && auth.user.role !== 'admin') return { name: 'library' }
  return true
})
```

**注意**：`needsSetup` 为 true 时**所有**路由都跳 `/setup`（包括 `/login`）——此时还没有任何账号，谈不上登录。

**后续任务各自注册自己的路由**（不要在这里预先注册还不存在的视图）：
- Task 9 在 `routes` 数组里加 `{ path: '/', name: 'library', component: () => import('./views/LibraryView.vue') }`
- Task 11 加 `{ path: '/book/:id', name: 'reader', component: () => import('./views/ReaderView.vue') }`
- Task 14 加 `{ path: '/settings', name: 'settings', component: () => import('./views/SettingsView.vue'), meta: { admin: true } }` 和 `{ path: '/users', name: 'users', component: () => import('./views/UsersView.vue'), meta: { admin: true } }`

- [ ] **Step 6: 运行测试与类型检查**

```bash
cd web && npx vitest run && npx vue-tsc --noEmit
```
Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add web/src/
git commit -m "feat: auth views, store and route guards

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 9: 书架页

**Files:**
- Create: `web/src/views/LibraryView.vue`、`web/src/components/ProgressBar.vue`、`web/src/stores/library.ts`
- Test: `web/src/views/LibraryView.test.ts`

**Interfaces:**
- Consumes: `api.books`、`api.importBook`、`api.deleteBook`、`api.coverUrl`（Task 7）
- Produces: `useLibraryStore()`：状态 `books: BookMeta[]`、`loading: boolean`、`error: string | null`；方法 `load()`、`importBook(file)`、`remove(id)`。

**规格要求（务必逐条落实）：**
- 两列网格；封面比例 3:4，`object-fit: cover`；`has_cover` 为 false 时显示占位块（灰底 + 书名首字母）。
- **书名和作者都单行省略号截断**（`white-space: nowrap; overflow: hidden; text-overflow: ellipsis`）——**绝不允许标题换行把作者行和进度条顶下去**。所有卡片的进度条必须对齐成一条线。
- 进度条用 GitHub 绿 `#1a7f37`；percent 为 0 显示"还没开始"，100 显示"已读 100%"。
- 「＋ 导入 epub」按钮**只有 admin 可见**（`auth.user.role === 'admin'`）。
- 封面用 `<img :src="api.coverUrl(book.id)">`，**失败时**（`@error`）回退到占位块。

- [ ] **Step 1: 写失败的测试**

```ts
it('truncates long titles with ellipsis instead of wrapping', async () => { ... })
it('shows the import button only for admins', async () => { ... })
it('shows a placeholder when the book has no cover', async () => { ... })
it('renders the progress label for zero, partial and full', async () => { ... })
```

（"truncates with ellipsis" 这条主要靠 CSS，测试断言**标题元素的 `title` 属性等于完整书名**且元素上有 `text-overflow: ellipsis` 的内联样式类——更稳的断言是给标题加 `class="book-title"`（样式表里定义 ellipsis），测试断言该 class 存在 + `title` 属性存在。）

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npx vitest run`
Expected: FAIL。

- [ ] **Step 3: 实现**

`web/src/stores/library.ts`：标准 Pinia store，`load()` 调 `api.books()`，`importBook(file)` 调 `api.importBook` 后 `load()`。

`web/src/views/LibraryView.vue`：顶栏（`☰` + "书架" + 管理员的「＋ 导入」）+ 网格 + 每张卡片。

`web/src/components/ProgressBar.vue`：
```vue
<script setup lang="ts">
defineProps<{ percent: number }>()
</script>

<template>
  <div class="progress-track"><div class="progress-fill" :style="{ width: `${Math.min(100, Math.max(0, percent))}%` }" /></div>
</template>

<style scoped>
.progress-track { height: 4px; background: var(--gh-canvas); border-radius: 2px; overflow: hidden; }
.progress-fill { height: 4px; background: var(--gh-green); border-radius: 2px; }
</style>
```

- [ ] **Step 4: 引入 CSS 变量并注册路由**

在 `web/src/main.ts` 里 import 一个 `styles.css`（新建），里面定义规格 §2.1 的全部 CSS 变量（浅色值放 `:root`，深浅两套由 Task 12 的 `.theme-dark` / `.theme-sepia` class 覆盖）+ 基础 reset：

```css
* { box-sizing: border-box; }
body {
  margin: 0;
  font-family: var(--font-ui);
  background: var(--gh-canvas);
  color: var(--gh-fg);
}
```

**完整的变量清单（必须全部定义，且语义如下）**——Task 8 的登录页已经在用其中几个，名字对不上会导致那些页面没样式：

```css
:root {
  /* 表面与背景 */
  --gh-bg: #ffffff;          /* 卡片、面板、输入框等"表面" */
  --gh-canvas: #f6f8fa;      /* 页面底色、内嵌区域（错误框、进度条槽） */
  --gh-border: #d0d7de;      /* 卡片/输入框边框 */
  --gh-border-muted: #e4e8ed;/* 分隔线 */
  --gh-sel: #b6d7ff;         /* 选中文字填充 */
  --gh-accent: #0969da;
  --gh-accent-muted: #ddf4ff;
  --gh-danger: #cf222e;      /* 错误文字与边框 */

  /* 文字 */
  --gh-fg: #1f2328;
  --gh-fg-muted: #656d76;
  --gh-fg-subtle: #8c959f;

  /* 词汇等级颜色（规格 §2.2） */
  --gh-green: #1a7f37;       /* 高中 */
  --gh-blue: #0969da;        /* 四级 */
  --gh-orange: #bc4c00;      /* 六级 */
  --gh-purple: #8250df;      /* 考研 */
  --gh-teal: #1b7c83;        /* 托福 */
  --gh-pink: #bf3989;        /* 雅思 */
  --gh-fg: #1f2328;          /* GRE —— 黑 */

  /* 字体 */
  --font-ui: -apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans", Helvetica, Arial, sans-serif;
  --font-reading: Charter, Georgia, "Times New Roman", serif;
}
```

**语义约定**：`--gh-bg` 是"表面"（白），`--gh-canvas` 是"页面底色/内嵌区"（灰）。登录页是**灰底上的白卡片**——卡片用 `--gh-bg`，页面用 `--gh-canvas`。

同时在 `web/src/router.ts` 的 `routes` 数组里加上书架路由（Task 8 只注册了 login/setup）：
```ts
{ path: '/', name: 'library', component: () => import('./views/LibraryView.vue') },
```

- [ ] **Step 5: 运行测试与类型检查**

```bash
cd web && npx vitest run && npx vue-tsc --noEmit
```
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add web/src/
git commit -m "feat: bookshelf view with covers and progress

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 10: 词汇等级链与划线

**Files:**
- Create: `web/src/lib/levels.ts`、`web/src/lib/annotate.ts`
- Test: `web/src/lib/levels.test.ts`、`web/src/lib/annotate.test.ts`

**Interfaces:**
- Consumes: 无（纯前端逻辑）
- Produces:
  ```ts
  // lib/levels.ts
  export interface LevelDef { tag: string; label: string; color: string }
  // 从易到难的完整链（规格 §2.2）。
  export const LEVELS: LevelDef[]
  // 默认选中的等级（与后端 preferences.Default() 一致）。
  export const DEFAULT_LEVEL = 'cet4'
  // 等级链上的序号（越小越简单）。
  export function levelIndex(tag: string): number
  // 选中 level 时应包含的所有等级（含自己）。
  export function includedLevels(level: string): string[]
  // 从 data-l 字符串（空格分隔）里取链序号最小的等级 tag。
  export function lowestLevel(dataL: string): string | null
  ```
  ```ts
  // lib/annotate.ts
  // 给章节容器里的 span 上划线：data-l 与 included 有交集的 span 加 class="lv-<tag>"。
  export function applyUnderlines(container: HTMLElement, included: string[]): void
  // 移除所有划线 class。
  export function clearUnderlines(container: HTMLElement): void
  ```

**关键规则（规格 §4.1，实现时不可走偏）：**
- `data-l` 的**顺序不可依赖**——必须用 `levelIndex` 取最小值，不能取 `data-l` 的首尾元素。
- `data-l` 为空的 span（不在 ECDICT 里）**绝不划线**。
- 划线 class 用**链序号最小**的那个等级的颜色，**与用户当前选择无关**（固定）。
- 选中六级 → included = {gk, cet4, cet6}。选中 GRE → included = 全部 7 个。

- [ ] **Step 1: 写失败的测试**

`web/src/lib/levels.test.ts`：
```ts
it('includes all easier levels when a level is selected', () => {
  expect(includedLevels('cet6').sort()).toEqual(['cet4', 'cet6', 'gk'])
})
it('treats gk as including only itself', () => {
  expect(includedLevels('gk')).toEqual(['gk'])
})
it('treats gre as including everything', () => {
  expect(includedLevels('gre')).toHaveLength(7)
})
it('picks the lowest chain index regardless of data-l order', () => {
  expect(lowestLevel('cet6 gk cet4')).toBe('gk')
  expect(lowestLevel('ky cet6')).toBe('cet6')
})
it('returns null for an empty data-l', () => {
  expect(lowestLevel('')).toBeNull()
})
it('returns null for unknown tags', () => {
  expect(lowestLevel('zk oxford3000')).toBeNull()
})
it('falls back to the default level instead of underlining nothing', () => {
  // An unknown level must never produce an empty include set: that would
  // silently underline no word at all.
  expect(includedLevels('banana').length).toBeGreaterThan(0)
  expect(includedLevels('banana')).toEqual(includedLevels(DEFAULT_LEVEL))
})
```

`web/src/lib/annotate.test.ts`（用 `document.createElement` 造一段含 span 的 HTML）：
```ts
it('underlines only spans whose level is included', () => { ... })
it('never underlines a span with empty data-l', () => { ... })
it('clears all underlines', () => { ... })
it('gives a multi-level word the lowest level class', () => { ... })
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npx vitest run`
Expected: FAIL。

- [ ] **Step 3: 实现 levels.ts**

```ts
export interface LevelDef {
  tag: string
  label: string
  color: string
}

/** The vocabulary levels, easiest first. */
export const LEVELS: LevelDef[] = [
  { tag: 'gk', label: '高中', color: 'var(--gh-green)' },
  { tag: 'cet4', label: '四级', color: 'var(--gh-blue)' },
  { tag: 'cet6', label: '六级', color: 'var(--gh-orange)' },
  { tag: 'ky', label: '考研', color: 'var(--gh-purple)' },
  { tag: 'toefl', label: '托福', color: 'var(--gh-teal)' },
  { tag: 'ielts', label: '雅思', color: 'var(--gh-pink)' },
  { tag: 'gre', label: 'GRE', color: 'var(--gh-fg)' },
]

export function levelIndex(tag: string): number {
  return LEVELS.findIndex((l) => l.tag === tag)
}

export function includedLevels(level: string): string[] {
  const idx = levelIndex(level)
  // An unknown level must never yield an empty set: that would underline
  // nothing at all, silently. Fall back to the default level instead.
  if (idx < 0) return LEVELS.slice(0, levelIndex(DEFAULT_LEVEL) + 1).map((l) => l.tag)
  return LEVELS.slice(0, idx + 1).map((l) => l.tag)
}

export function lowestLevel(dataL: string): string | null {
  let best: string | null = null
  let bestIdx = Infinity
  for (const tag of dataL.split(/\s+/)) {
    if (!tag) continue
    const idx = levelIndex(tag)
    if (idx >= 0 && idx < bestIdx) {
      bestIdx = idx
      best = tag
    }
  }
  return best
}
```

- [ ] **Step 4: 实现 annotate.ts**

```ts
import { lowestLevel } from './levels'

const LV_CLASS = /^lv-/

export function applyUnderlines(container: HTMLElement, included: string[]): void {
  const set = new Set(included)
  const spans = container.querySelectorAll<HTMLElement>('span[data-l]')
  for (const span of spans) {
    span.classList.forEach((c) => { if (LV_CLASS.test(c)) span.classList.remove(c) })
    const dataL = span.getAttribute('data-l') ?? ''
    const tag = lowestLevel(dataL)
    if (!tag || !set.has(tag)) continue
    span.classList.add(`lv-${tag}`)
  }
}

export function clearUnderlines(container: HTMLElement): void {
  const spans = container.querySelectorAll<HTMLElement>('span[data-l]')
  for (const span of spans) {
    span.classList.forEach((c) => { if (LV_CLASS.test(c)) span.classList.remove(c) })
  }
}
```

**注意**：`lowestLevel` 返回的是词所属的最低等级，而"是否划线"要判断**这个最低等级是否在 included 集合里**。这与规格 §4.1 一致：选中六级时，一个只有 `gk` 标签的词（`lowestLevel` = gk）**会**被划线（gk 在 included 里），显示绿色。

- [ ] **Step 5: 写划线的 CSS**

在 `styles.css` 里：
```css
span.lv-gk    { border-bottom: 2px solid var(--gh-green); }
span.lv-cet4  { border-bottom: 2px solid var(--gh-blue); }
span.lv-cet6  { border-bottom: 2px solid var(--gh-orange); }
span.lv-ky    { border-bottom: 2px solid var(--gh-purple); }
span.lv-toefl { border-bottom: 2px solid var(--gh-teal); }
span.lv-ielts { border-bottom: 2px solid var(--gh-pink); }
span.lv-gre   { border-bottom: 2px solid var(--gh-fg); }
```

- [ ] **Step 6: 运行测试与类型检查**

```bash
cd web && npx vitest run && npx vue-tsc --noEmit
```
Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add web/src/
git commit -m "feat: vocabulary level chain and chapter underlining

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 11: 阅读器（章节渲染、滚动、进度、目录）

**Files:**
- Create: `web/src/views/ReaderView.vue`、`web/src/components/ChapterList.vue`、`web/src/components/TopBar.vue`、`web/src/lib/sentence.ts`
- Modify: `web/src/views/LibraryView.vue`（让书卡片可点击进阅读器）
- Test: `web/src/views/ReaderView.test.ts`

**Interfaces:**
- Consumes: `api.toc`、`api.chapter`、`api.getProgress`、`api.putProgress`、`api.coverUrl`（Task 7）；`applyUnderlines`（Task 10）
- Produces: `web/src/lib/sentence.ts` 导出 `sentenceOf(span: HTMLElement): string`——返回该词所在整句的原文（含标点）。

**依赖顺序说明**：本任务要用到"用户当前选的等级"来决定划线，而 `prefs` store 在 Task 12 才存在。为了让本任务可独立测试，**本任务用一个组件内的 `selectedLevel` ref（默认 `'cet4'`）**驱动划线；Task 15 再把它接到 `prefs` store 上。同样，`Aa` 和 `词汇` 两个按钮本任务先渲染但不接行为，Task 12/13/15 再填。

**规格要求：**
- 顶栏：`☰`（展开章节目录）、章节标题、`Aa`（阅读设置，Task 12 接）、`词汇`（等级面板，Task 13 接）。本任务里 `Aa` 和 `词汇` 按钮先占位（disabled 或留空 handler），Task 12/13 填。
- 正文用 `v-html` 渲染 `chapter.html`，**不做任何 HTML 拼接**。
- 章节切换时**先加载新章节，再渲染**。
- 进度：滚动停止 800ms 后 `api.putProgress(bookId, {chapter_idx, sentence_idx, percent})`。
  - `sentence_idx` = 当前视口顶部那个词的 `data-s`。取法：找视口顶部可见的第一个带 `data-s` 的 span。
  - `percent` = 全书百分比，算法见规格 §5.1.1：`(前面章节累计句数 + 当前章已读句数) / 全书总句数 × 100`。未加载的章节按平均句数估算。
- 恢复：`api.getProgress(bookId)` → 加载该章 → 找 `data-s = sentence_idx` 的 span → `scrollIntoView`。
- 章节目录：`api.toc(bookId)` → `[{index, title}]`；点一项跳到该章。
- 切章时**立即**保存进度（不等 800ms）。

- [ ] **Step 1: 写失败的测试**

```ts
it('renders the chapter html with v-html', async () => { ... })
it('scrolls to the saved sentence on open', async () => { ... })
it('saves progress after scrolling stops', async () => { ... })
it('saves progress immediately when switching chapters', async () => { ... })
it('lists chapters in the chapter drawer', async () => { ... })
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npx vitest run`
Expected: FAIL。

- [ ] **Step 3: 实现 `lib/sentence.ts`**

这个文件在 Task 11 里创建（虽然 §9 的目录清单把它归在 Task 12 前，但它是阅读器的一部分）。

```ts
/**
 * Returns the full text of the sentence containing the given word span,
 * including the punctuation between words (which lives outside the spans).
 *
 * Uses the DOM Range API so entity-encoded text is decoded correctly.
 */
export function sentenceOf(span: HTMLElement): string {
  const chapter = span.closest('[data-chapter]') as HTMLElement | null
  const scope = chapter ?? span.parentElement
  if (!scope) return span.textContent ?? ''

  const n = Number(span.getAttribute('data-s'))
  if (Number.isNaN(n)) return span.textContent ?? ''

  const spans = Array.from(scope.querySelectorAll<HTMLElement>('span[data-s]'))
  const first = spans.find((s) => Number(s.getAttribute('data-s')) === n)
  const next = spans.find((s) => Number(s.getAttribute('data-s')) === n + 1)
  if (!first) return span.textContent ?? ''

  const range = document.createRange()
  range.setStartBefore(first)
  if (next) {
    range.setEndBefore(next)
  } else {
    // Last sentence: extend to the end of the block that contains it.
    const block = first.closest('p,div,li,blockquote,h1,h2,h3,h4,h5,h6') ?? first.parentElement
    if (block) {
      range.setEndAfter(block.lastChild ?? block)
    } else {
      range.selectNodeContents(scope)
    }
  }
  return range.toString().trim()
}
```

**边界（规格 §4.4）**：最后一句的 `data-s = N+1` 不存在，必须走 `setEndAfter(block.lastChild)` 这条兜底路径；`block.lastChild` 可能为 null，此时 `setEndAfter(null)` 会抛错——所以代码里用 `?? block`（退到块本身）。

- [ ] **Step 4: 实现 ReaderView**

`web/src/views/ReaderView.vue` 要点：

```vue
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
import { applyUnderlines } from '../lib/annotate'
import { includedLevels } from '../lib/levels'

const route = useRoute()
const bookId = computed(() => Number(route.params.id))

const chapters = ref<ChapterMeta[]>([])
const chapterIdx = ref(0)
const html = ref('')
const title = ref('')
const bodyEl = ref<HTMLElement | null>(null)
const chapterEl = ref<HTMLElement | null>(null)
const drawerOpen = ref(false)
const selectedLevel = ref('cet4')   // Task 13 换成 prefs store
const sentenceCounts = ref<Map<number, number>>(new Map())

const included = computed(() => includedLevels(selectedLevel.value))

async function loadChapter(idx: number, restoreSentence = -1) {
  const ch = await api.chapter(bookId.value, idx)
  chapterIdx.value = idx
  title.value = ch.title
  html.value = ch.html
  await nextTick()
  if (bodyEl.value) applyUnderlines(bodyEl.value, included.value)
  if (restoreSentence >= 0) {
    const target = bodyEl.value?.querySelector<HTMLElement>(`span[data-s="${restoreSentence}"]`)
    target?.scrollIntoView()
  }
}
</script>
```

模板里正文：
```html
<div ref="bodyEl" class="reader-body" v-html="html" />
```

**不要**用 `:key` 反复重建正文——重建会丢失滚动位置和 DOM 引用。用 `html.value` 更新 + `nextTick` 后重新划线。

进度保存：
```ts
let saveTimer: number | undefined
function currentSentenceIdx(): number {
  const el = bodyEl.value
  if (!el) return 0
  const spans = el.querySelectorAll<HTMLElement>('span[data-s]')
  for (const s of spans) {
    const r = s.getBoundingClientRect()
    if (r.bottom > 0) return Number(s.getAttribute('data-s')) ?? 0
  }
  return 0
}
function scheduleSave() {
  if (saveTimer !== undefined) window.clearTimeout(saveTimer)
  saveTimer = window.setTimeout(() => { void saveProgress() }, 800)
}
async function saveProgress() {
  await api.putProgress(bookId.value, {
    chapter_idx: chapterIdx.value,
    sentence_idx: currentSentenceIdx(),
    percent: bookPercent(),
  })
}
```

全书百分比（规格 §5.1.1）：

```ts
function bookPercent(): number {
  const loaded = chapters.value.map((c) => sentenceCounts.value.get(c.index) ?? 0)
  const loadedCount = loaded.filter((n) => n > 0)
  // Chapters not yet loaded are estimated at the average loaded length.
  const estimate = loadedCount.length
    ? loadedCount.reduce((a, b) => a + b, 0) / loadedCount.length
    : 1
  const counts = loaded.map((n) => (n > 0 ? n : estimate))
  const total = counts.reduce((a, b) => a + b, 0)
  if (total === 0) return 0
  let before = 0
  for (let i = 0; i < chapterIdx.value; i++) before += counts[i]
  const inChapter = counts[chapterIdx.value] ?? 0
  const done = currentSentenceIdx()
  return Math.min(100, ((before + (inChapter ? done / inChapter : 0)) / total) * 100)
}
```

`sentenceCounts` 在每章加载后，从该章最后一个 span 的 `data-s` + 1 得出该章句数。

- [ ] **Step 5: 实现 TopBar 与 ChapterList，并注册路由**

`TopBar.vue`：`props: { title: string }`，`emits: { menu: [], prefs: [], levels: [] }`。三个按钮 `☰` / `Aa` / `词汇`。

`ChapterList.vue`：`props: { chapters: ChapterMeta[], current: number }`，`emits: { select: [number], close: [] }`。侧边栏样式（规格 §3.1）。

在 `web/src/router.ts` 的 `routes` 数组里加上阅读器路由：
```ts
{ path: '/book/:id', name: 'reader', component: () => import('./views/ReaderView.vue') },
```

**同时让书架卡片能点进阅读器**（这一步和路由注册必须同时做，否则卡片链接指向不存在的路由）：
- `LibraryView.vue` 里每张书卡片用 `<RouterLink :to="{ name: 'reader', params: { id: book.id } }">` 包住**书名和封面**（或整张卡片，但**管理员的「删除」按钮必须在 RouterLink 之外**，否则点删除会跳转）。
- 删除按钮用 `@click.stop` 阻止事件冒泡。
- 卡片本身保持 `<article>`/`<div>` 结构，RouterLink 只包可点击部分，这样样式里的省略号、进度条对齐不受影响。

- [ ] **Step 6: 运行测试与类型检查**

```bash
cd web && npx vitest run && npx vue-tsc --noEmit
```
Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add web/src/
git commit -m "feat: reader with chapter rendering, scrolling and progress

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 12: 阅读偏好（字号/行距/主题/页宽）

**Files:**
- Create: `web/src/stores/prefs.ts`、`web/src/components/PrefsPanel.vue`
- Modify: `web/src/views/ReaderView.vue`（接上 store）、`web/src/styles.css`（补深色/米黄两套变量）
- Test: `web/src/stores/prefs.test.ts`

**Interfaces:**
- Consumes: `api.getPreferences`、`api.putPreferences`（Task 7）
- Produces: `usePrefsStore()`：状态 `prefs: Preferences`、`loaded: boolean`；方法 `load()`、`update(patch: Partial<Preferences>)`。
  - `update` 先本地改（立即生效），再 `api.putPreferences` 落库。
  - `theme` 为 `dark` 时给根元素加 class `theme-dark`，CSS 变量切换到规格 §2.1 的深色值。
  - `font_size` / `line_height` / `para_gap` / `page_width` 通过 CSS 变量传给正文容器。

**规格要求（§3.4）：**
| 偏好 | 范围 | 默认 |
|---|---|---|
| 字号 | 14–28px | 17px |
| 行高 | 1.5–2.2 | 1.85 |
| 段距 | 0.5–1.5em | 1em |
| 页面宽度 | 32–52em（最大 720px） | 42em |
| 背景 | 白 / 米黄 / 暗色 | 白 |

米黄档用 `#f5ecd9`（页面底）+ `#faf6ec`（正文区），文字保持 `#1f2328`。

- [ ] **Step 1: 写失败的测试**

```ts
it('loads preferences from the server', async () => { ... })
it('applies a change locally before the request resolves', async () => { ... })
it('sends only the changed fields', async () => { ... })
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npx vitest run`
Expected: FAIL。

- [ ] **Step 3: 实现 store 与面板**

`web/src/stores/prefs.ts`：
```ts
import { defineStore } from 'pinia'
import { api } from '../api/client'
import type { Preferences } from '../api/types'

export const usePrefsStore = defineStore('prefs', {
  state: () => ({
    prefs: {
      font_size: 17, line_height: 1.85, para_gap: 1.0,
      page_width: 42, theme: 'light', level: 'cet4',
    } as Preferences,
    loaded: false,
  }),
  actions: {
    async load() {
      try {
        this.prefs = await api.getPreferences()
      } catch {
        // keep defaults
      }
      this.loaded = true
      this.applyToDocument()
    },
    async update(patch: Partial<Preferences>) {
      const prev = { ...this.prefs }
      this.prefs = { ...this.prefs, ...patch }
      this.applyToDocument()
      try {
        const saved = await api.putPreferences(patch)
        this.prefs = saved
      } catch {
        this.prefs = prev
        this.applyToDocument()
      }
    },
    applyToDocument() {
      const root = document.documentElement
      root.classList.toggle('theme-dark', this.prefs.theme === 'dark')
      root.classList.toggle('theme-sepia', this.prefs.theme === 'sepia')
      root.style.setProperty('--reader-font-size', `${this.prefs.font_size}px`)
      root.style.setProperty('--reader-line-height', String(this.prefs.line_height))
      root.style.setProperty('--reader-para-gap', `${this.prefs.para_gap}em`)
      root.style.setProperty('--reader-page-width', `${this.prefs.page_width}em`)
    },
  },
})
```

`web/src/styles.css` 定义全部 CSS 变量（浅色 + `.theme-sepia` + `.theme-dark` 三套）+ 基础样式。

`PrefsPanel.vue`：四个滑块 + 一个三选一的背景切换（白 / 米黄 / 暗色）。

- [ ] **Step 4: 接进 ReaderView**

ReaderView 里引入 store 并在 `onMounted` 加载偏好：
```ts
import { usePrefsStore } from '../stores/prefs'
const prefs = usePrefsStore()
onMounted(() => { void prefs.load() })
```

正文的样式用 CSS 变量：
```html
<div ref="bodyEl" class="reader-body" v-html="html" />
```
```css
.reader-body {
  font-family: var(--font-reading);
  font-size: var(--reader-font-size, 17px);
  line-height: var(--reader-line-height, 1.85);
  max-width: min(var(--reader-page-width, 42em), 720px);
  margin: 0 auto;
}
.reader-body p { margin: 0 0 var(--reader-para-gap, 1em); }
```

- [ ] **Step 5: 运行测试与类型检查**

```bash
cd web && npx vitest run && npx vue-tsc --noEmit
```
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add web/src/
git commit -m "feat: reading preferences synced per account

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 13: 查词、翻译与 AI 精讲弹窗

**Files:**
- Create: `web/src/components/BottomSheet.vue`、`web/src/components/WordSheet.vue`、`web/src/components/TranslateSheet.vue`、`web/src/components/LevelPanel.vue`
- Modify: `web/src/views/ReaderView.vue`（点击判定 + 弹窗挂载）
- Test: `web/src/components/WordSheet.test.ts`、`web/src/components/TranslateSheet.test.ts`、`web/src/views/ReaderView.test.ts`

**Interfaces:**
- Consumes: `api.lookup`、`api.translate`、`api.explain`（Task 7）；`sentenceOf`（Task 11）；`includedLevels` / `LEVELS`（Task 10）；`usePrefsStore`（Task 12）
- Produces:
  - `BottomSheet.vue`：`props: { open: boolean }`，`emits: { close: [] }`。内容在插槽里。**关闭方式只有两种**：点遮罩、或下拉顶部小横条。没有"收起"按钮。实现下拉关闭：在小横条上监听 `pointerdown` → 记录起点，监听 `pointermove`/`pointerup`，位移 > 40px 向上则 `emit('close')`。
  - `WordSheet.vue`：`props: { word: string, info: WordInfo | null, loading: boolean, error: string | null }`。
  - `TranslateSheet.vue`：`props: { sentence: string, translation: string | null, explanation: Explanation | null, loading: boolean, error: string | null }`，`emits: { explain: [] }`。
  - `LevelPanel.vue`：`props: { current: string }`，`emits: { select: [string] }`。

**规格要求（§4.2–§4.6）：**
- **单击等 250ms** 才弹词义框；这期间检测到双击就取消词义框、直接弹整句翻译。
- **双击**（桌面）或**长按 500ms**（触屏）→ 整句翻译。
- 长按要 `preventDefault` 掉浏览器的文本选择。
- 词义弹窗：单词斜体 + 音标 + 词性 + 英文释义 + 中文翻译。**标题显示被点的原词形**（`data-w`），返回的词元作为次要信息。
- **词性从释义行首解析**：ECDICT 的释义是多行，每行开头是 `n.` / `v.` / `adj.` 等。前端按行拆分，取行首的词性前缀。
- **查不到（404）** → 显示"词典未收录"，不空白、不报错。
- 翻译弹窗：英文原句 + 中文翻译 + 「AI 精讲」按钮（**无图标**）。
- 点「AI 精讲」才发 `api.explain`。展开后分「句子结构」「固定搭配」两块。
- **AI 返回无标记时**（`structure` 有内容、`collocations` 为空）→ 「固定搭配」区显示"暂无"。
- 抽屉从底部升起，顶部两角 8px 圆角 + 36×4px 小横条。展开精讲后抽屉约占屏幕 55%。
- 选中词的高亮：`#b6d7ff` 蓝底（`background: var(--gh-sel)`）。

- [ ] **Step 1: 写失败的测试**

```ts
// WordSheet
it('shows a not-in-dictionary message when lookup returns 404', () => { ... })
it('shows the clicked surface form as the title', () => { ... })
it('parses the part of speech from the definition line prefix', () => { ... })

// TranslateSheet
it('does not request the explanation until the button is clicked', () => { ... })
it('shows structure and collocations in two blocks', () => { ... })
it('shows a placeholder in the collocations block when it is empty', () => { ... })

// ReaderView
it('opens the word sheet 250ms after a single click', async () => { ... })
it('cancels the word sheet when a double click arrives', async () => { ... })
it('opens the translate sheet on a double click', async () => { ... })
it('opens the translate sheet on a long press', async () => { ... })
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npx vitest run`
Expected: FAIL。

- [ ] **Step 3: 实现点击判定（ReaderView 里的关键逻辑）**

```ts
const CLICK_DELAY = 250
const LONG_PRESS_MS = 500

let clickTimer: number | undefined
let pressTimer: number | undefined
let pressStart = { x: 0, y: 0 }
let longPressFired = false

function onWordPointerDown(e: PointerEvent) {
  const target = (e.target as HTMLElement).closest('span[data-w]') as HTMLElement | null
  if (!target) return
  pressStart = { x: e.clientX, y: e.clientY }
  longPressFired = false
  pressTimer = window.setTimeout(() => {
    longPressFired = true
    openTranslate(target)
  }, LONG_PRESS_MS)
}

function onWordPointerUp(e: PointerEvent) {
  const target = (e.target as HTMLElement).closest('span[data-w]') as HTMLElement | null
  if (pressTimer !== undefined) { window.clearTimeout(pressTimer); pressTimer = undefined }
  if (!target || longPressFired) return
  if (Math.abs(e.clientX - pressStart.x) > 8 || Math.abs(e.clientY - pressStart.y) > 8) return
  scheduleWord(target)
}

function scheduleWord(span: HTMLElement) {
  if (clickTimer !== undefined) window.clearTimeout(clickTimer)
  clickTimer = window.setTimeout(() => { openWord(span) }, CLICK_DELAY)
}

function cancelPendingWord() {
  if (clickTimer !== undefined) { window.clearTimeout(clickTimer); clickTimer = undefined }
}
```

**双击的判定**：在正文的 `dblclick` 事件上（`@dblclick`）先 `cancelPendingWord()`，再 `openTranslate(span)`。`dblclick` 事件的目标就是被双击的 span。

**长按**：`pointerdown` 后 500ms 触发，触发时 `preventDefault` 阻止文本选择（并把 `user-select: none` 临时加到正文上再移除）。

- [ ] **Step 4: 实现弹窗组件**

按 Interfaces 段的签名实现四个组件。样式严格用 CSS 变量，不用字面色值。

`BottomSheet.vue` 的遮罩用 `background: rgba(31,35,40,.4)`——这是**唯一**允许写字面色值的地方（它是遮罩，不是文字/表面色）。

- [ ] **Step 5: 运行测试与类型检查**

```bash
cd web && npx vitest run && npx vue-tsc --noEmit
```
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add web/src/
git commit -m "feat: word lookup, sentence translation and AI explanation sheets

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 14: 管理页（设置与账号）

**Files:**
- Create: `web/src/views/SettingsView.vue`、`web/src/views/UsersView.vue`、`web/src/components/SideNav.vue`
- Modify: `web/src/views/LibraryView.vue`、`web/src/views/ReaderView.vue`（接上侧边栏）
- Test: `web/src/views/SettingsView.test.ts`、`web/src/views/UsersView.test.ts`

**Interfaces:**
- Consumes: `api.getSettings`、`api.putSettings`、`api.listUsers`、`api.createUser`、`api.deleteUser`（Task 7）；`useAuthStore`（Task 8）
- Produces: `SideNav.vue`：`props: { admin: boolean }`，`emits: { navigate: [string], logout: [] }`。

**规格要求（§3.1、§3.7）：**
- `SideNav.vue` 结构：品牌行 → 「阅读」区（书架）→ 「管理」区（设置、账号管理，**仅 admin 可见**）→ 底部当前账号 + 退出。
- **☰ 的行为规则**：**阅读页**展开**章节目录**（`ChapterList`），**其他页面**展开**全局导航**（`SideNav`）。
- 设置页：三个 Key 输入框，已配置显示掩码（`••••••••4f2a`），**禁用态**；可填新值覆盖；「清除全部」按钮发三个空字符串（`putSettings` 的值类型是 `string | null`，空字符串 = 清除）。
- 账号管理页：上半现有账号列表（用户名 + 角色标签 + 删除按钮），下半新建表单（用户名、密码、角色下拉）。
- **删除自己或最后一个管理员时，后端返回 400** → 前端显示错误提示，不静默失败。

- [ ] **Step 1: 写失败的测试**

```ts
// SettingsView
it('shows masked keys and never the plaintext', async () => { ... })
it('sends empty strings when clearing all keys', async () => { ... })
// UsersView
it('shows the error when deleting the last admin fails with 400', async () => { ... })
it('creates a user and refreshes the list', async () => { ... })
// SideNav
it('hides the management section for readers', async () => { ... })
```

- [ ] **Step 2: 运行测试确认失败**

Run: `cd web && npx vitest run`
Expected: FAIL。

- [ ] **Step 3: 实现组件与页面，并注册路由**

按规格 §3.1 / §3.7 的结构实现。

在 `web/src/router.ts` 的 `routes` 数组里加上两条管理路由：
```ts
{ path: '/settings', name: 'settings', component: () => import('./views/SettingsView.vue'), meta: { admin: true } },
{ path: '/users', name: 'users', component: () => import('./views/UsersView.vue'), meta: { admin: true } },
```

- [ ] **Step 4: 接上 ☰ 的上下文行为**

书架页 / 设置页 / 账号页：`☰` → `SideNav`。
阅读页：`☰` → `ChapterList`（Task 11 已做）。

- [ ] **Step 5: 运行测试与类型检查**

```bash
cd web && npx vitest run && npx vue-tsc --noEmit
```
Expected: PASS。

- [ ] **Step 6: 提交**

```bash
git add web/src/
git commit -m "feat: admin settings, user management and navigation sidebar

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

### Task 15: 端到端接线与构建验证

**Files:**
- Modify: `web/src/views/ReaderView.vue`（接上 `LevelPanel` 与 `prefs` 的 level）
- Modify: `web/src/main.ts`（确保 `styles.css` 被 import）
- Test: 手动验证 + 构建

**Interfaces:**
- Consumes: 全部前置任务的产物
- Produces: `web/dist/` 可被 Go 后端直接服务。

**这是把前面任务接起来的收尾任务**，不是新功能：
- ReaderView 的「词汇」按钮打开 `LevelPanel`，选择后 `prefs.update({ level })`，并**立即重新划线**（`applyUnderlines(bodyEl, includedLevels(newLevel))`）。
- 「Aa」按钮打开 `PrefsPanel`。
- `main.ts` 里 `import './styles.css'`。
- 确认 `web/.gitignore`（或根 `.gitignore`）已忽略 `web/node_modules/`、`web/dist/`（根 `.gitignore` 已有，**不要**提交构建产物）。

- [ ] **Step 1: 接上等级面板与偏好面板**

ReaderView：
```ts
async function selectLevel(tag: string) {
  await prefs.update({ level: tag })
  if (bodyEl.value) applyUnderlines(bodyEl.value, includedLevels(tag))
  levelPanelOpen.value = false
}
```

- [ ] **Step 2: 构建**

```bash
cd web && npx vite build
```
Expected: 产出 `web/dist/index.html` 与 `web/dist/assets/*`。

- [ ] **Step 3: 本地联调**

```bash
# 终端 1：起后端（需要 ECDICT 路径才会导入词典，但前端冒烟不需要词典）
GOPROXY=https://goproxy.cn OPENREAD_ECDICT_PATH= go run ./cmd/openread

# 终端 2：起前端 dev server
cd web && npx vite
```

人工检查清单（逐条确认，记录结果）：
1. 打开 `http://localhost:5173` → 自动跳到**创建管理员**页（空库）。
2. 创建管理员 → 自动进书架（空书库）。
3. 书架页看到「＋ 导入 epub」（管理员可见）。
4. 导入一本 epub → 书架出现卡片，封面、书名、作者、进度条。
5. 点书 → 进阅读页，正文渲染，划线按默认等级（四级）出现。
6. 单击一个词 → 250ms 后弹词义（音标、词性、释义、翻译）。
7. 双击一个词 → 弹整句翻译，不弹词义。
8. 点「AI 精讲」→ 展开「句子结构」「固定搭配」两块。
9. 滚动 → 停 800ms → 刷新页面 → 回到原位置。
10. 点「词汇」→ 选「六级」→ 划线变化（多出六级的词）。
11. 切到暗色主题 → 颜色整体切换，正文仍清晰。
12. 登出 → 登入 → 偏好（等级、字号）还在。

**每一条都要实际跑一遍并记录结果**。若某条不通过，**修掉再继续**，不要在报告里写"未验证"。

- [ ] **Step 4: 全量测试**

```bash
GOPROXY=https://goproxy.cn go test ./...
cd web && npx vitest run && npx vue-tsc --noEmit && npx vite build
```
Expected: 全绿。

- [ ] **Step 5: 提交**

```bash
git add web/src/ web/.gitignore 2>/dev/null || git add web/src/
git commit -m "feat: wire level panel and preferences into the reader

Co-Authored-By: Claude Code <noreply@anthropic.com>"
```

---

## 完成定义

全部 15 个任务完成，且满足：

1. `GOPROXY=https://goproxy.cn go test ./...` 全绿。
2. `cd web && npx vitest run` 全绿。
3. `cd web && npx vue-tsc --noEmit` 无类型错误（`strict: true`）。
4. `cd web && npx vite build` 产出 `web/dist/`。
5. Task 15 的 12 条人工检查项**全部实际验证通过**。
6. **规格 §6 的六处后端补充全部落地并有测试覆盖。**
7. 硬性安全要求复核通过：
   - API Key 任何路径都不返回明文（`GET /api/admin/settings` 只有掩码）
   - `PUT /api/admin/settings` 接受 `null`（不改）和 `""`（清除）两种语义
   - 删账号不能删自己、不能删最后一个管理员
   - `reader` 访问管理接口返回 403
   - 未登录访问受保护接口返回 401
8. 视觉符合规格 §2：GitHub 配色、正文衬线体、UI 无衬线体、无渐变、无 emoji 图标、无 ✨。
9. `web/node_modules/` 与 `web/dist/` **未**被提交。

---

## 附：Review Focus 的测试落点

规格 Review Focus 的五条，在本计划中的归属：

| # | 状况 | 落在哪个任务 |
|---|---|---|
| 1 | 未登录访问受保护路由 | Task 8（路由守卫测试） |
| 2 | `preferences` 记录不存在时的读写 | Task 1（`TestGetReturnsDefaultsWhenNoRow`）+ Task 2（`TestPreferencesGetReturnsDefaultsForNewUser`） |
| 3 | `data-l` 为空的 span | Task 10（`it('never underlines a span with empty data-l')`） |
| 4 | AI 精讲无标记 | Task 6（后端切分）+ Task 13（前端「暂无」占位） |
| 5 | 书库列表某本书无进度记录 | Task 5（`TestListBooksProgressIsZeroWhenNone`） |
