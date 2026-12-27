CREATE TABLE progress (
  book_id INTEGER PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
  chapter_idx INTEGER NOT NULL DEFAULT 0,
  sentence_idx INTEGER NOT NULL DEFAULT 0,
  percent REAL NOT NULL DEFAULT 0,
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE preferences (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  font_size INTEGER NOT NULL,
  line_height REAL NOT NULL,
  para_gap REAL NOT NULL,
  page_width REAL NOT NULL,
  theme TEXT NOT NULL,
  level TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
