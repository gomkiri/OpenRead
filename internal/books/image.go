package books

import (
	"database/sql"
	"net/url"
	"strings"

	"openread/internal/epub"
)

func ChapterImage(db *sql.DB, id int64, chapter int, source string) ([]byte, string, error) {
	return ChapterImageIn(db, "", id, chapter, source)
}

func ChapterImageIn(db *sql.DB, root string, id int64, chapter int, source string) ([]byte, string, error) {
	var file string
	if err := db.QueryRow("SELECT file_path FROM books WHERE id = ?", id).Scan(&file); err != nil {
		return nil, "", err
	}
	file, err := resolvePath(root, file)
	if err != nil {
		return nil, "", err
	}
	return epub.Image(file, chapter, source)
}

func imageURL(prefix, source string) string {
	ref, err := url.Parse(strings.TrimSpace(source))
	if err != nil || ref.Scheme != "" || ref.Host != "" || ref.Path == "" || strings.HasPrefix(ref.Path, "/") {
		return source
	}
	query := url.Values{"src": {ref.EscapedPath()}}
	endpoint := url.URL{Path: prefix, RawQuery: query.Encode(), Fragment: ref.Fragment}
	return endpoint.String()
}
