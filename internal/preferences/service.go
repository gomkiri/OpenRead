// Package preferences stores per-user reading preferences: font size, line
// height, paragraph gap, page width, colour theme and the selected
// vocabulary level.
package preferences

import (
	"database/sql"
	"errors"
	"fmt"
)

// Themes a reader can pick.
const (
	ThemeLight    = "light"
	ThemeSepia    = "sepia"
	ThemeDark     = "dark"
	ThemeDarkSoft = "dark-soft"
)

// Vocabulary level tags, easiest first. The frontend expands a selected
// level into the set of all easier levels.
const (
	LevelGK    = "gk"
	LevelCET4  = "cet4"
	LevelCET6  = "cet6"
	LevelKY    = "ky"
	LevelTOEFL = "toefl"
	LevelIELTS = "ielts"
	LevelGRE   = "gre"
)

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

// Sentinel errors returned when a preference value is outside its allowed set.
var (
	ErrInvalidTheme = errors.New("invalid theme")
	ErrInvalidLevel = errors.New("invalid level")
	ErrInvalidRange = errors.New("invalid preference value out of range")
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
	return get(db, "user_id", userID)
}

func GetLocal(db *sql.DB) (Preferences, error) {
	return get(db, "id", 1)
}

func get(db *sql.DB, key string, id int64) (Preferences, error) {
	var p Preferences
	err := db.QueryRow(`
        SELECT font_size, line_height, para_gap, page_width, theme, level
        FROM preferences WHERE `+key+` = ?`, id).
		Scan(&p.FontSize, &p.LineHeight, &p.ParaGap, &p.PageWidth, &p.Theme, &p.Level)
	if err == sql.ErrNoRows {
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("get preferences: %w", err)
	}
	// A row written by an older build (or directly in the DB) may hold values
	// outside the allowed sets. Degrade to the defaults rather than handing
	// callers an invalid level or theme.
	if err := Validate(p); err != nil {
		return Default(), nil
	}
	return p, nil
}

// Set writes userID's preferences, inserting on first use. Values outside the
// allowed sets are rejected and nothing is written.
func Set(db *sql.DB, userID int64, p Preferences) error {
	return set(db, "user_id", userID, p)
}

func SetLocal(db *sql.DB, p Preferences) error {
	return set(db, "id", 1, p)
}

func set(db *sql.DB, key string, id int64, p Preferences) error {
	if err := Validate(p); err != nil {
		return err
	}
	_, err := db.Exec(`
        INSERT INTO preferences(`+key+`, font_size, line_height, para_gap, page_width, theme, level)
        VALUES(?, ?, ?, ?, ?, ?, ?)
        ON CONFLICT(`+key+`) DO UPDATE SET
            font_size = excluded.font_size,
            line_height = excluded.line_height,
            para_gap = excluded.para_gap,
            page_width = excluded.page_width,
            theme = excluded.theme,
            level = excluded.level,
            updated_at = datetime('now')`,
		id, p.FontSize, p.LineHeight, p.ParaGap, p.PageWidth, p.Theme, p.Level)
	if err != nil {
		return fmt.Errorf("set preferences: %w", err)
	}
	return nil
}

// Validate reports whether p's values are within the allowed sets. It returns
// ErrInvalidTheme, ErrInvalidLevel or ErrInvalidRange.
func Validate(p Preferences) error {
	switch p.Theme {
	case ThemeLight, ThemeSepia, ThemeDark, ThemeDarkSoft:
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
