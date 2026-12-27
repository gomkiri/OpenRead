package books

import (
	"io"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/net/html"

	"openread/internal/epub"
)

// Resolve EPUB URLs on read so existing books can use their stored archive.
func chapterURLs(markup, filePath string, id int64, chapter int, local bool) string {
	imagePrefix := "/api/books/" + strconv.FormatInt(id, 10) + "/chapters/" + strconv.Itoa(chapter) + "/image"
	chapterPaths := sync.OnceValue(func() []string {
		paths, _ := epub.ChapterPaths(filePath)
		return paths
	})
	tokenizer := html.NewTokenizer(strings.NewReader(markup))
	var output strings.Builder
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			if tokenizer.Err() != io.EOF {
				if local {
					return output.String()
				}
				return markup
			}
			return output.String()
		case html.StartTagToken, html.SelfClosingTagToken:
			raw := string(tokenizer.Raw())
			token := tokenizer.Token()
			changed := false
			if token.Data == "a" {
				changed = rewriteChapterLink(&token, chapter, chapterPaths)
			}
			if local {
				sanitizeLocalChapterTag(&token, imagePrefix)
				output.WriteString(token.String())
				continue
			}
			for i, attr := range token.Attr {
				switch {
				case token.Data == "img" && attr.Key == "src",
					token.Data == "image" && (attr.Key == "href" || attr.Key == "xlink:href"):
					if rewritten := imageURL(imagePrefix, attr.Val); rewritten != attr.Val {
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

func sanitizeLocalChapterTag(token *html.Token, imagePrefix string) {
	var image string
	token.Attr = slices.DeleteFunc(token.Attr, func(attr html.Attribute) bool {
		switch attr.Key {
		case "src", "href", "xlink:href":
			if token.Data == "a" && attr.Key == "href" && strings.HasPrefix(strings.TrimSpace(attr.Val), "#") {
				return false
			}
			if token.Data == "img" && attr.Key == "src" || token.Data == "image" && attr.Key != "src" {
				if rewritten := imageURL(imagePrefix, attr.Val); rewritten != attr.Val {
					image = rewritten
				}
			}
			return true
		case "srcset", "poster", "style", "action", "formaction", "ping", "background", "target", "download", "data-openread-image":
			return true
		}
		return false
	})
	if image != "" {
		token.Attr = append(token.Attr, html.Attribute{Key: "data-openread-image", Val: image})
	}
}

func rewriteChapterLink(token *html.Token, chapter int, chapterPaths func() []string) bool {
	for i, attr := range token.Attr {
		if attr.Key != "href" {
			continue
		}
		ref, err := url.Parse(strings.TrimSpace(attr.Val))
		if err != nil || ref.Scheme != "" || ref.Host != "" || ref.Path == "" || strings.HasPrefix(ref.Path, "/") {
			return false
		}

		paths := chapterPaths()
		if chapter < 0 || chapter >= len(paths) {
			return false
		}
		destination := strings.ToLower(path.Join(path.Dir(paths[chapter]), ref.Path))
		index := slices.Index(paths, destination)
		if index == -1 {
			return false
		}
		token.Attr[i].Val = "#" + ref.EscapedFragment()
		token.Attr = slices.DeleteFunc(token.Attr, func(attr html.Attribute) bool {
			return attr.Key == "target" || attr.Key == "download" || attr.Key == "data-reader-chapter"
		})
		token.Attr = append(token.Attr, html.Attribute{Key: "data-reader-chapter", Val: strconv.Itoa(index)})
		return true
	}
	return false
}
