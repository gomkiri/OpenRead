# OpenRead 前端设计与后端补充设计

日期：2026-12-17
状态：待用户审核
前置文档：`docs/superpowers/specs/2026-11-05-openread-design.md`（后端设计，已实现）

---

## 1. 这一轮要解决什么

后端已经完成并上线（`gomkiri/OpenRead`，分支 `main`）。这一轮做**前端**：书库、阅读器、词汇划线、查词与翻译弹窗、管理页、登录页。

设计过程中做了**四轮视觉确认**，用户逐项拍板。最终结论：**仿 GitHub 的视觉风格**——中性灰底、细边框、6px 圆角、克制的强调色，不做多余设计，不带"AI 生成"的痕迹（无渐变、无 emoji 图标、无拟物）。

### 已定但与后端设计文档不同的两点（以本文为准）

1. **词汇等级从"多选"改为"单选一条链"**。原设计写的是"可多选勾选"，实际实现改为单选：选一个等级，自动包含所有更简单的等级。后端不感知这个规则，纯前端逻辑。
2. **多等级词取最低等级染色**。一个词属于多个等级时，划线用其中**最低**（最简单）的等级颜色。这保证同一个词的线色固定，不随用户当前选择变化。

---

## 2. 视觉规范

### 2.1 配色（GitHub light / dark）

浅色（正文、书架、设置、登录）：

| 用途 | 色值 |
|---|---|
| 背景 | `#ffffff` |
| 次级背景（顶栏、卡片底、进度条槽） | `#f6f8fa` |
| 边框 | `#d0d7de` |
| 浅边框（分隔线） | `#e4e8ed` |
| 正文 | `#1f2328` |
| 次要文字 | `#656d76` |
| 占位文字 | `#8c959f` |
| 强调色（按钮、选中项） | `#0969da` |
| 强调色浅底 | `#ddf4ff` |
| 选中文字填充 | `#b6d7ff` |
| 危险（删除） | `#cf222e` |

深色（仅阅读主题第三档）：

| 用途 | 色值 |
|---|---|
| 背景 | `#0d1117` |
| 次级背景 | `#161b22` |
| 边框 | `#30363d` |
| 正文 | `#c9d1d9` |
| 次要文字 | `#8b949e` |
| 强调色 | `#58a6ff` |

### 2.2 词汇等级颜色（固定，七档）

| 等级 | ECDICT tag | 颜色 |
|---|---|---|
| 高中 | `gk` | 绿 `#1a7f37` |
| 四级 | `cet4` | 蓝 `#0969da` |
| 六级 | `cet6` | 橙 `#bc4c00` |
| 考研 | `ky` | 紫 `#8250df` |
| 托福 | `toefl` | 青 `#1b7c83` |
| 雅思 | `ielts` | 粉 `#bf3989` |
| GRE | `gre` | 黑 `#1f2328` |

### 2.3 字体

- **正文（小说内容）**：衬线体 `Charter, Georgia, "Times New Roman", serif`。阅读长篇英文用衬线体是行业惯例，且与 GitHub 风格的 UI 无衬线形成清晰层次。
- **UI（顶栏、按钮、面板、表单）**：系统无衬线 `-apple-system, BlinkMacSystemFont, "Segoe UI", "Noto Sans", Helvetica, Arial, sans-serif`。

### 2.4 圆角与间距

- 圆角统一 `6px`（弹窗、按钮、输入框、封面），胶囊标签用 `14px`（等级标签）。
- 面板圆角 `8px`。
- 手机上弹窗从底部升起时顶部两角也用 `8px`。

### 2.5 禁用项（明确不做）

- ❌ 渐变背景、玻璃拟态、投影堆叠
- ❌ emoji 作为功能图标（`✨ AI 精讲` 的 ✨ 已去掉）
- ❌ 圆角胶囊"标签风"堆叠
- ❌ 深浅色跟随系统自动切换（阅读主题三档由用户显式选择）

---

## 3. 页面结构

```
未登录 ─→ /api/auth/setup-status 返回 needs_setup=true
        └→ 创建管理员页
未登录 ─→ 否则
        └→ 登录页

已登录 ─┬→ 书架        (/)
        ├→ 阅读器      (/book/:id)
        ├→ 设置        (/settings)      仅管理员
        └→ 账号管理    (/users)          仅管理员
```

### 3.1 顶栏 ☰ 按钮的行为规则

同一个按钮，按当前页面区分：

| 页面 | 展开内容 |
|---|---|
| **阅读页** | 章节目录（顶部有「← 书架」返回书架） |
| **书架 / 设置 / 账号管理** | 全局导航侧边栏 |

侧边栏结构（全局导航）：

```
┌─────────────────┐
│ OR  OpenRead    │
├─────────────────┤
│ 阅读             │
│   ▤ 书架         │  ← 当前页高亮
├─────────────────┤
│ 管理             │  ← 读者角色不显示这一整块
│   ⚙ 设置   [API] │
│   👤 账号管理 [3]│
├─────────────────┤
│ G gomkiri（管理员）│
└─────────────────┘
```

阅读页的目录侧边栏**不含管理入口**——读者在书里不该看到设置。

### 3.2 书架

- 两列网格（手机）；封面比例 3:4。
- 卡片内容：封面、书名、作者、进度条、"已读 x%"。
- **书名和作者都单行省略号截断**（`text-overflow: ellipsis`），保证所有卡片的作者行和进度条对齐成一条线。绝不允许标题换行把下面的内容顶下去。
- 进度条用 GitHub 绿 `#1a7f37`；进度 0 显示"还没开始"；100% 保持绿色。
- 「＋ 导入 epub」按钮**只有管理员可见**。

### 3.3 阅读页

- 顶栏：`☰`（目录）、章节标题、`Aa`（阅读设置）、`词汇`（等级面板）。
- 正文：单栏，垂直连续滚动。**v1 不做左右分页**（见 §7）。
- 底部不设浮动工具栏，所有控制都在顶栏，避免遮挡正文。

### 3.4 阅读设置面板（点 `Aa`）

四个偏好项，全部存服务器按账号同步：

| 偏好 | 范围 | 默认 |
|---|---|---|
| 字号 | 14–28px | 17px |
| 行高 | 1.5–2.2 | 1.85 |
| 段间距 | 0.5–1.5em | 1em |
| 页面宽度 | 32–52em（居中，最大 720px） | 42em |
| 背景 | 白 / 米黄 / 暗色 | 白 |

米黄档用 `#f5ecd9`（页面底）+ `#faf6ec`（正文区），文字保持 `#1f2328`。

### 3.5 词汇等级面板（点 `词汇`）

- 浮层面板，从右上角「词汇」按钮下方弹出，浮在正文上方。
- 7 个胶囊标签，单选。当前选中项深色填充（`#1f2328` 底 + 白字）；**已自动包含**的更低等级显示浅灰底 + 深字；未包含的最淡。
- 选六级时：高中、四级 = 已包含；考研、托福、雅思、GRE = 未包含。
- 面板顶部一行小字说明："选中的等级会自动包含所有更简单的等级。"

### 3.6 登录页 / 创建管理员页

居中卡片，GitHub 风格。表单：用户名、密码（登录）；用户名、密码、确认密码（创建管理员）。

- 「创建管理员」页只在数据库无任何管理员时出现（`/api/auth/setup-status` 返回 `needs_setup=true`）。
- 创建成功后自动登录并进入书架。

### 3.7 管理页

**设置页**：三个 Key 输入框（DeepSeek / 火山 Access / 火山 Secret）。已配置的显示为掩码 `••••••••4f2a`（禁用态输入框）。填入新值即覆盖。提供「清除全部」。

**账号管理页**：上半现有账号列表（用户名 + 角色标签 + 删除），下半新建表单（用户名、密码、角色下拉）。

---

## 4. 三层交互（核心）

### 4.1 单词划线

后端预处理产出的章节 HTML 里，每个词是：

```html
<span data-w="acknowledged" data-l="cet4 cet6 ky" data-s="42">acknowledged</span>
```

- `data-w`：原词形（用于查词）
- `data-l`：该词所属等级，**空格分隔**；不在 ECDICT 中的词为空字符串（**绝不划线**）
- `data-s`：本章第几句（**0 起，章节内计数**，每章从 0 重新开始）

**⚠️ `data-l` 的顺序不可依赖。** 它是 ECDICT 原始 tag 的顺序，恰好常常与链序一致，但这是巧合。**必须用链索引表把每个 tag 映射成序号，再取最小值**，不能直接取 `data-l` 的第一个或最后一个。

**前端划线规则**：
1. 用户当前选择的等级构成一个"包含集合"（选中六级 = {gk, cet4, cet6}）。
2. 词的 `data-l` 与包含集合有交集 → 划线。
3. 划线颜色 = 该词 `data-l` 中**链序号最小**的等级对应的颜色（与当前选择无关，固定）。

样式：`border-bottom: 2px solid <等级色>`，不加背景。

### 4.2 单击 → 词义弹窗

- 单击后**等 250ms** 才弹窗；这期间若检测到双击，取消词义弹窗。
- 弹窗内容：单词（斜体）、音标、词性、英文释义、中文翻译。
- 数据来自 `GET /api/lookup?word=<data-w 的原词形>`。词形还原在后端做，前端直接传原词形即可。
- **查词返回的是词元（lemma）**，不是被点的那个词形。例如点 `acknowledged`，返回的 `word` 字段是 `acknowledge`。弹窗标题应显示**被点的原词形**（来自 `data-w`），把返回的词元作为次要信息（如"acknowledge"）。
- **词性不在独立字段里**。ECDICT 把词性嵌在释义字符串的开头，且一行一个词性（`n. 真相` / `adj. 真实的`）。前端按行拆分，取每行开头的 `n.` / `v.` / `adj.` 等前缀作为词性标签。
- 弹窗底部若该词有等级，用小圆点标出等级。
- **查不到（404）**：ECDICT 未收录的词（如专有名词、生僻人名）会 404。弹窗要显示"词典未收录"，不能空白或报错。

### 4.3 双击 / 长按 → 整句翻译弹窗

- **双击**（桌面）：触发整句翻译。
- **长按 500ms**（触屏）：触发整句翻译。同时需阻止浏览器默认的文本选择行为。
- 弹窗内容：英文原句 + 中文翻译（来自 `POST /api/translate`）。
- 底部「AI 精讲」按钮（**无图标**）→ 点击后才发 `POST /api/explain`，展开后分「句子结构」「固定搭配」两块。

### 4.3.1 AI 精讲的返回结构（后端要改）

后端目前 `ai.Explain` 只返回**一个自由文本**（`{"explanation": "..."}`），system prompt 只是"用中文简要解释句子结构和固定搭配"，不保证有分段标记。前端若靠启发式切分标题会很脆弱。

**改法（后端）**：让 `POST /api/explain` 返回**两个独立字段**：

```json
{ "structure": "句子结构讲解…", "collocations": "固定搭配讲解…" }
```

实现方式：改 system prompt，要求模型**严格输出两段**，段首用固定标记（如 `【结构】` / `【搭配】`）；后端按标记切成两个字段。**若模型没按标记输出**，把整段文本放进 `structure`，`collocations` 留空——前端要能处理一栏为空的情况。

这样前端直接渲染两个区块，不需要猜分隔符。

### 4.4 句子原文的还原（前端职责）

后端只给了 `data-s`（句号），没给句子本身。标点不在 span 里（在 span 之间的文本节点中）。

**还原算法**（用浏览器原生 Range API，不解析 HTML 字符串）：

1. 点击的 span 有 `data-s = N`。
2. 在章节 DOM 里找到 `data-s = N` 的**第一个** span → `start`。
3. 找到 `data-s = N+1` 的**第一个** span → `end`；若不存在，取最后一个 `data-s = N` 的 span 的**下一个兄弟节点**（若是最后一个子节点则向上找到父节点的下一个兄弟）。
4. `Range.setStartBefore(start)`、`Range.setEndBefore(end)`，`range.toString()` 即为整句原文（含标点）。

**边界情况**：
- 章节最后一句：`data-s = N+1` 不存在，走第 3 步的兜底路径，必须能处理"该 span 是块级元素的最后一个子节点"的情况（向上找父节点的下一个兄弟）。
- 纯标点组成的句子（如 `...`）不产生任何 `data-s` span，会导致 `N+1` 不存在，同样走兜底路径。

### 4.4.1 句子粒度的已知限制（接受，不改后端）

后端切句规则是：句末标点后**接大写字母或开引号**才算断句。因此：

- `"Go away," he said. she turned and left.` → 会被当成**一句**（`she` 小写）。
- `He counted 1, 2, 3. 4 was missing.` → 会被当成**一句**（`4` 是数字）。

**实测影响**：在《Pride and Prejudice》全文 5949 个句子块上统计，"句号 + 下一词小写"这种真正的误合并只有 **9 处（0.15%）**，且其中 6 处是 `Mrs. F.` / `Colonel F.` 这类单个字母缩写。其余看似合并的case，原文本来就是一个句子（Austen 原文如 "handsome! and his sisters are charming women."）。

**裁决：不改后端切句逻辑。** 放宽规则会误伤 `3.14`、`Mr.`、`U.S.` 等，且收益只覆盖 0.15%；翻译拿到连在一起的两句仍然可读，不会导致功能失效。前端按后端给出的 `data-s` 粒度翻译即可。

### 4.5 弹窗样式

底部抽屉（bottom sheet）：

- 从底部升起，顶部两角 8px 圆角，顶部有一条 36×4px 的小横条（拖动把手）。
- 词义和翻译是**同一个抽屉的两种内容**。
- 展开「AI 精讲」后抽屉高度约到屏幕 55%，正文仍剩 45%。
- **关闭方式**：点击正文区域，或下拉小横条。没有「收起」按钮。
- 抽屉底部用一层 40% 灰的遮罩（`rgba(31,35,40,.4)`）。

### 4.6 选中词的高亮

被点击的词在正文中显示为 `#b6d7ff` 蓝底填充（GitHub 的文字选中色）。

---

## 5. 阅读进度

### 5.1 保存

- 滚动停止 800ms 后保存一次；切换章节时立即保存。
- 保存内容：`PUT /api/books/{id}/progress`，body `{chapter_idx, sentence_idx, percent}`。
- `sentence_idx` = 当前视口顶部那个词的 `data-s`。
- `percent` = **整本书**的百分比（0–100），由前端计算。

### 5.1.1 全书百分比的算法

后端的 `progress.percent` 是**一本书一个值**，不是每章一个。问题是章节长短差别很大（第一章 2 页，中间某章 40 页），所以不能简单用 `chapter_idx / 总章节数`。

**算法**（前端）：
```
percent = (前面章节的累计句数 + 当前章内已读句数) / 全书总句数 × 100
```
- 每章的句数 = 该章最后一个 span 的 `data-s` + 1。没有该章数据时按 1 估。
- 全书总句数 = 各章句数之和。
- 前端已加载的章节才得到精确句数；**未加载的章节按平均句数估算**。随着阅读推进，估算会逐渐被真实数据替换，百分比只增不减地收敛。

**这是估算值，不是精确值。** 但它至少随阅读进度单调增长，且比"章节序号 / 章节数"合理得多（不会因为第一章短就显示 20%）。

### 5.1.2 书架上的进度条怎么拿

书架页要显示**每本书**的进度，但 `GET /api/books` 现在**不返回进度**。

**后端改法（§6.5）**：给 `GET /api/books` 的返回项加上当前用户的 `chapter_idx` / `sentence_idx` / `percent`，这样前端只需**一次** `GET /api/books` 就能渲染整个书架的进度条，不必为每本书再发一次进度请求（N+1）。

前端因此只需**一次** `GET /api/books` 就能渲染整个书架的进度条。

### 5.2 恢复

- 打开书时 `GET /api/books/{id}/progress`。
- 若 `chapter_idx` 有效，加载该章节 HTML 后找到 `data-s = sentence_idx` 的 span，滚动到它。
- 找不到（章节被重新导入过）则回退到章节开头。

### 5.3 章节加载

- `GET /api/books/{id}` → 目录数组 `[{index, title}]`。
- `GET /api/books/{id}/chapters/{idx}` → `{title, html}`。
- **v1 按需加载**：进入某章才请求，章节内不预加载下一章（滚动到底时可预取下一章）。

---

## 6. 后端需要补充的六处

前端要跑起来，后端得加这些。改动都不大。

### 6.1 `preferences` 表 + 接口（新增）

存储每账号的阅读偏好与词汇等级选择。

```sql
CREATE TABLE IF NOT EXISTS preferences (
  user_id     INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  font_size   INTEGER NOT NULL DEFAULT 17,
  line_height REAL    NOT NULL DEFAULT 1.85,
  para_gap    REAL    NOT NULL DEFAULT 1.0,
  page_width  REAL    NOT NULL DEFAULT 42.0,
  theme       TEXT    NOT NULL DEFAULT 'light',   -- light | sepia | dark
  level       TEXT    NOT NULL DEFAULT 'cet4',     -- 单选等级，自动包含更低等级
  updated_at  TEXT    NOT NULL DEFAULT (datetime('now'))
);
```

- `GET /api/preferences` → 当前用户的偏好（不存在则返回默认值）。
- `PUT /api/preferences` → 部分更新（只传要改的字段）。
- 任何登录用户可读写自己的偏好；**不能读写别人的**（只按 `ctx` 里的当前用户 id 查，**不接路径参数**）。
- `level` 存的是链上的位置（`gk`/`cet4`/`cet6`/`ky`/`toefl`/`ielts`/`gre`），前端负责展开成包含集合。

**JSON 字段名用 snake_case**（`font_size`、`line_height`、`para_gap`、`page_width`、`theme`、`level`），与现有所有 DTO 一致。`GET` 返回全部六个字段，**不含** `updated_at`。`PUT` 返回更新后的完整对象。

**数据库迁移**：`db.Open` 每次启动都会重跑 `schema.sql`（全部是 `CREATE TABLE IF NOT EXISTS`），所以**把上面的 DDL 加进 `schema.sql` 即可自动建表**，已有数据库无需额外迁移步骤。

### 6.2 `GET /api/auth/setup-status`（新增）

```json
{ "needs_setup": true }
```

- **无需登录**即可访问（前端要在登录前问它）。
- 语义必须与 `auth.SetupAdmin` 的实际行为一致：`SetupAdmin` 只在 **`users` 表完全为空**时才能成功（`internal/auth/auth.go` 数的是所有用户，不是管理员数）。所以 `needs_setup` 的定义是 **"一个用户都没有"**，不是"没有管理员"。
  - 现实中"有读者但没管理员"的状态不可达：管理员删自己会被 §6.4 拦住，而删共同管理员后至少还剩一个（§6.4 的原子删除保证并发下也不会归零）。
- 只返回一个布尔值，不能泄露任何账号信息。
- **这条规则只写一处**：`auth.UsersCount(db)` 是唯一实现，`SetupAdmin` 与 `handleSetupStatus` 都调它。两处各写一份 `SELECT COUNT(*) FROM users` 的话，改一处就可能让两者悄悄不一致——而那正是锁死部署的机制。

### 6.3 `PUT /api/admin/settings` 支持清空（修改）

现在传空值会被忽略（`handlers.go:470`）。需要区分"没传这个字段"和"传了空字符串要清除"。

改法：请求体改用 `map[string]*string`，值为 `nil`（JSON `null`）表示"不修改"，值为 `""` 表示"清除"。前端「清除全部」按钮发三个空字符串。

**确认过**：存 `""` 后 `settings.Get` 返回空串，`translate`/`ai` 会判定为 `ErrNotConfigured`（未配置），`GET /api/admin/settings` 的掩码也返回 `""`——语义自洽。

### 6.4 删账号保护（修改）

`DELETE /api/admin/users/{id}` 现在能删掉自己、能删掉最后一个管理员，会把服务器锁死。

**改法**：把规则收进 `auth.DeleteUser(db, actorID, targetID) error`（领域规则归 service 包），并用**一条原子 SQL** 同时完成检查和删除：

```sql
DELETE FROM users
 WHERE id = ?
   AND (role <> 'admin' OR (SELECT COUNT(*) FROM users WHERE role = 'admin') > 1)
```

- 删自己 → `auth.ErrDeleteSelf` → 400
- 删最后一个管理员 → `auth.ErrDeleteLastAdmin` → 400
- 目标不存在 → `sql.ErrNoRows` → 404

**为什么必须是一条语句**：先查计数、再查角色、再删除是三个独立语句，**并发下会被交错**——两个管理员互删可以双双通过检查，最终 `admins = 0`。那种状态下 `users` 表非空（还有读者）→ `needs_setup` 为 false → 但 `POST /api/auth/setup` 返回 409 → **部署永久失去所有管理功能，且 API 无法恢复**。SQLite 在语句执行期间持有写锁，单条语句的 COUNT 子查询读到的是已提交状态，因此交错不可能发生。

**这条规则的可达性**：通过 HTTP，"最后一个管理员"分支实际上不可达——执行者永远是管理员，只能删**别人**，所以检查时至少有两个管理员。真正防住锁死的是"不能删自己"。但原子写法仍然必要，因为它让规格的承诺成为代码的事实，而不是依赖自我删除守卫的巧合；而且一旦将来出现非管理员也能删账号的路径（例如 CLI），规则已经就位。

**回归测试必须是确定性的**：并发交错无法靠"跑 20 轮碰运气"来测——那种测试在旧的有 bug 的代码上也会通过。正确做法是**用一个连接 `BEGIN IMMEDIATE` 占住写锁**，让另一个连接的 DELETE 确实阻塞（用 200ms 的 select 证明它还卡着），再 COMMIT 放锁，断言那条语句醒来后返回 `ErrDeleteLastAdmin` 且管理员剩 1 个。

### 6.5 `GET /api/books` 返回当前用户的进度（修改）

现在书库列表不含进度，前端要为每本书各发一次 `GET /api/books/{id}/progress`（N+1）。

改法：`GET /api/books` 的每项加上 `chapter_idx` / `sentence_idx` / `percent`（当前登录用户的）。

**实现**：handler 遍历 `books.List(db)` 的结果，对每本调 `progress.Get(s.db, u.ID, book.ID)`。**`books` 包保持不知道 `progress` 包的存在**（分层不被破坏）。书库规模是"主人 + 几个朋友"，N 次查询完全可接受，不为此写 JOIN。

**没有进度记录时，三个字段必须是 0 而不是缺失**——前端直接拿它们渲染进度条，缺字段会渲染出 `undefined%`。

### 6.6 `POST /api/explain` 返回结构化两段（修改）

见 §4.3.1。当前只返回单段自由文本，前端无法可靠地拆成「句子结构」「固定搭配」。

改法：system prompt 要求模型用固定标记分段，后端切成两个字段返回 `{structure, collocations}`。模型没按标记输出时，`structure` 放全文、`collocations` 留空。

---

## 7. 明确不做（v1）

| 项 | 理由 |
|---|---|
| **左右分页** | 工作量最大、最易做砸（各种屏幕宽度下"整页恰好放得下"）。v1 只做连续滚动，但**代码结构上把渲染模式抽出来**，加一个 `paged` 模式不用重写正文逻辑。v1.1 再做。 |
| 生词本 / 复习 / 背诵 | 原设计已列为非目标。 |
| 逐段中英对照排版 | 翻译只在弹窗里。 |
| 开放注册 / 找回密码 | 账号由管理员创建。 |
| 移动端原生 App | v1 只保证响应式网页。 |
| 离线阅读 / PWA | 暂不做（架构上不排斥）。 |

---

## 8. 技术选型

| 项 | 选择 | 理由 |
|---|---|---|
| 框架 | Vue 3（`<script setup>` + Composition API） | 响应式状态管理对"划线随等级选择实时变化"这类需求很直接 |
| 构建 | Vite 5 | 快，产物直接输出到 `web/dist`（后端 SPA fallback 已就位） |
| 语言 | TypeScript | 章节 HTML 的 `data-w`/`data-l`/`data-s` 解析需要类型约束 |
| 路由 | vue-router 4 | |
| 状态 | Pinia | 偏好、当前用户、当前书 |
| 样式 | 原生 CSS + CSS 变量 | 不引 UI 框架——GitHub 风格靠精确控制变量实现，框架反而碍事；且为将来 Capacitor 打包减依赖 |
| HTTP | `fetch` 封装一层薄客户端 | 只需要几组调用，不值得引 axios |

**不引 epub.js、不引 UI 组件库、不引 CSS 框架。** 正文由后端预处理，前端只渲染。

---

## 9. 前端目录结构

```
web/
├── index.html
├── package.json
├── vite.config.ts        # build.outDir = 'dist'，与后端 web/dist 对齐
├── tsconfig.json
└── src/
    ├── main.ts
    ├── App.vue
    ├── router.ts
    ├── api/
    │   ├── client.ts     # fetch 封装，统一错误处理
    │   └── types.ts      # 后端 DTO 的 TS 类型
    ├── stores/
    │   ├── auth.ts       # 当前用户、登录态
    │   ├── prefs.ts      # 阅读偏好 + 词汇等级
    │   └── library.ts    # 书库、目录
    ├── lib/
    │   ├── levels.ts     # 等级链定义、包含集合展开、颜色映射
    │   ├── sentence.ts   # Range API 还原整句原文
    │   └── annotate.ts   # 章节 HTML 的划线装饰
    ├── components/
    │   ├── TopBar.vue
    │   ├── SideNav.vue
    │   ├── ChapterList.vue
    │   ├── BottomSheet.vue    # 通用底部抽屉
    │   ├── WordSheet.vue      # 词义抽屉
    │   ├── TranslateSheet.vue # 翻译 + AI 精讲抽屉
    │   ├── LevelPanel.vue
    │   ├── PrefsPanel.vue
    │   └── ProgressBar.vue
    └── views/
        ├── LoginView.vue
        ├── SetupView.vue
        ├── LibraryView.vue
        ├── ReaderView.vue
        ├── SettingsView.vue
        └── UsersView.vue
```

---

## 10. 与后端的接口对照

| 前端用途 | 方法 | 路径 | 权限 |
|---|---|---|---|
| 判断是否需要创建管理员 | GET | `/api/auth/setup-status` | 公开 |
| 创建管理员 | POST | `/api/auth/setup` | 公开（仅当无任何用户） |
| 登录 | POST | `/api/auth/login` | 公开 |
| 登出 | POST | `/api/auth/logout` | 登录 |
| 当前用户 | GET | `/api/auth/me` | 登录 |
| 书库列表（含我的进度） | GET | `/api/books` | 登录 |
| 导入 epub | POST | `/api/books/import` | 管理员 |
| 删除书 | DELETE | `/api/books/{id}` | 管理员 |
| 目录 | GET | `/api/books/{id}` | 登录 |
| 章节正文 | GET | `/api/books/{id}/chapters/{idx}` | 登录 |
| 封面 | GET | `/api/books/{id}/cover` | 登录 |
| 读进度 | GET/PUT | `/api/books/{id}/progress` | 登录 |
| 查词 | GET | `/api/lookup?word=` | 登录 |
| 翻译 | POST | `/api/translate` | 登录 |
| AI 精讲 | POST | `/api/explain` | 登录 |
| **阅读偏好** | GET/PUT | `/api/preferences` | 登录（仅自己） |
| API Key 设置 | GET/PUT | `/api/admin/settings` | 管理员 |
| 账号管理 | GET/POST/DELETE | `/api/admin/users` | 管理员 |

标 **粗体** 的是本轮要新增或修改的（§6.1 / §6.2 / §6.3 / §6.4 / §6.5 / §6.6）。其余接口的 JSON 结构已与现有 DTO 逐字段核对过，无需改动。

---

## 11. 质量要求

- **正文 HTML 必须用 `v-html` 渲染**（后端已产出最终 HTML）。后端已做净化：丢弃 `<script>`/`<style>`/`<iframe>`/`<object>`/`<embed>`，剥离 `on*` 事件属性和 `javascript:`/`vbscript:` 链接。前端不再重复净化，但**不做任何 HTML 字符串拼接**——只读 `data-*` 属性。
- 查词、翻译、AI 三个请求都要有加载态和错误态（"未配置"对应 409，"上游失败"对应 502）。
- API Key 永远不出现在前端：设置页只拿到掩码。**前端不得尝试读取完整 Key**。
- 交互延迟可感知上限：点词到出弹窗 ≤ 300ms（250ms 判定 + 渲染 + 本地请求）。
- 手机上所有可点区域 ≥ 44×44px。
- 触摸目标之间不留 < 8px 的间隙。

---

## 12. 实施顺序建议

1. **后端补充**（§6 的六处）——都很小，先做完让前端能对着真接口写。
2. **前端骨架**：Vite + TS + 路由 + 登录/创建管理员 + API 客户端。
3. **书架**：列表、封面、进度条、导入（管理员）。
4. **阅读器**：章节加载、正文渲染、滚动、进度保存与恢复。
5. **划线**：等级链、包含集合展开、按链序号最小者染色。
6. **交互**：单击查词、双击/长按翻译、AI 精讲、三个抽屉。
7. **偏好**：设置面板 + `preferences` 同步。
8. **管理页**：设置、账号管理。

---

## 13. 留给实现者的注意

- `data-s` 是**章节内**的句子序号（每章从 0 开始），不是全书。还原句子时只在当前章节 DOM 内找。
- 句子还原必须用 Range API，不要 `innerHTML` 解析——章节 HTML 里有实体（`&amp;`、`&rsquo;`），字符串解析会拿到未解码的实体。
- **`data-l` 的顺序不可依赖**（见 §4.1）：必须用链索引表取最小链序号，不能取 `data-l` 的首尾元素。
- 章节里可能有 `<img>`（epub 内嵌图片），后端没有重写图片路径——**v1 先不处理图片显示**，图片元素原样渲染即可（`src` 指向的相对路径大概率 404，不影响文字阅读）。
- 进度保存要防抖，别每滚一下就发请求。
- 切换等级后要重新给整章正文上色——正文可能上千个 span，用 `requestAnimationFrame` 分批处理避免卡顿。
- **封面**：`GET /api/books/{id}/cover` 直接返回原始字节，用 `http.DetectContentType` 猜类型，**比例不固定**。用 `object-fit: cover` 塞进 3:4 的框里。`has_cover: false` 时显示占位块（书名首字母或灰色底）。
- **开发环境**：Vite dev server 跑在另一个端口，`/api/*` 需要配 proxy 到后端，否则 cookie session 不会带上。`vite.config.ts` 里配 `server.proxy`。
- **部署注意**：后端的 `spaDir` 是**相对当前工作目录**的 `"web/dist"`（`internal/httpapi/server.go:18`）。所以生产部署时，**必须从仓库根目录启动二进制**，否则静态资源 404。
- `data-l` 为空的 span（不在 ECDICT 中）**绝不划线**。
