package books

import (
	"database/sql"
	"io"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"openread/internal/epub"
)

func ChapterImage(db *sql.DB, id int64, chapter int, source string) ([]byte, string, error) {
	var file string
	if err := db.QueryRow("SELECT file_path FROM books WHERE id = ?", id).Scan(&file); err != nil {
		return nil, "", err
	}
	return epub.Image(file, chapter, source)
}

// Resolve image URLs when serving the chapter, so books already imported
// into the database can use their stored EPUB without a migration.
func chapterImageURLs(markup string, id int64, chapter int) string {
	prefix := "/api/books/" + strconv.FormatInt(id, 10) + "/chapters/" + strconv.Itoa(chapter) + "/image"
	tokenizer := html.NewTokenizer(strings.NewReader(markup))
	var output strings.Builder
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			if tokenizer.Err() != io.EOF {
				return markup
			}
			return output.String()
		case html.StartTagToken, html.SelfClosingTagToken:
			raw := string(tokenizer.Raw())
			token := tokenizer.Token()
			changed := false
			for i, attr := range token.Attr {
				switch {
				case token.Data == "img" && attr.Key == "src",
					token.Data == "image" && (attr.Key == "href" || attr.Key == "xlink:href"):
					if rewritten := imageURL(prefix, attr.Val); rewritten != attr.Val {
						token.Attr[i].Val = rewritten
						changed = true
					}
				}
			}
			if changed {
				output.WriteString(token.String())
			} else {
				output.WriteString(raw)
			}
		default:
			output.Write(tokenizer.Raw())
		}
	}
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
