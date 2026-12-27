// Package epub parses the structural skeleton of an EPUB archive: the
// container, OPF package document, spine order, navigation titles and cover
// image. It does not clean or annotate chapter text; that is a later stage.
package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"

	"golang.org/x/net/html"
)

// Book is the structural result of parsing an EPUB.
type Book struct {
	Title    string
	Author   string
	Cover    []byte
	Chapters []Chapter
}

// Chapter is a single spine entry: its resolved title and the raw XHTML
// content, ready for later cleaning/annotation.
type Chapter struct {
	Title string
	HTML  string
}

// Parse opens the EPUB at path and extracts the title, author, spine-ordered
// chapters (raw XHTML) and, when present, the cover image bytes. A missing
// cover is not an error; Cover stays nil.
func Parse(epubPath string) (*Book, error) {
	return parse(epubPath, 0)
}

func parse(epubPath string, maxChapterBytes int) (*Book, error) {
	zr, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, fmt.Errorf("open epub: %w", err)
	}
	defer zr.Close()

	files := indexZip(&zr.Reader)

	opf, opfDir, err := readPackage(files)
	if err != nil {
		return nil, err
	}
	manifest := manifestByID(opf)

	book := &Book{
		Title:  metadataValue(opf.Metadata, "title"),
		Author: metadataValue(opf.Metadata, "creator"),
	}

	// Navigation titles keyed by lowercased full zip path. The EPUB2 NCX is
	// filled first so the EPUB3 nav.xhtml, when present, takes precedence. A
	// nav/NCX item that the OPF declares but that is missing or corrupt is an
	// error, not a silent fallback to <title>/basename.
	titles := make(map[string]string)
	if ncx, ok := ncxItem(opf, manifest); ok {
		ncxFull := fullPath(opfDir, ncx.Href)
		doc, err := readZip(files, ncxFull)
		if err != nil {
			return nil, fmt.Errorf("read ncx %q: %w", ncx.Href, err)
		}
		ncxTitles, err := parseNCX(doc)
		if err != nil {
			return nil, fmt.Errorf("parse ncx %q: %w", ncx.Href, err)
		}
		ncxDir := path.Dir(ncxFull)
		for href, title := range ncxTitles {
			titles[fullPath(ncxDir, href)] = title
		}
	}
	if nav, ok := navItem(opf.Manifest.Items); ok {
		navFull := fullPath(opfDir, nav.Href)
		doc, err := readZip(files, navFull)
		if err != nil {
			return nil, fmt.Errorf("read nav %q: %w", nav.Href, err)
		}
		navTitles, err := parseNavTitles(doc)
		if err != nil {
			return nil, fmt.Errorf("parse nav %q: %w", nav.Href, err)
		}
		navDir := path.Dir(navFull)
		for href, title := range navTitles {
			titles[fullPath(navDir, href)] = title
		}
	}

	spine, err := chapterItems(opf, manifest)
	if err != nil {
		return nil, err
	}
	for _, it := range spine {
		full := fullPath(opfDir, it.Href)
		doc, err := readZip(files, full)
		if err != nil {
			return nil, fmt.Errorf("read chapter %q: %w", it.Href, err)
		}
		if maxChapterBytes > 0 {
			if len(doc) >= maxChapterBytes {
				return nil, ErrImportLimit
			}
			maxChapterBytes -= len(doc)
		}
		book.Chapters = append(book.Chapters, Chapter{
			Title: titleFor(titles, full, doc, it.Href),
			HTML:  string(doc),
		})
	}

	if it, ok := coverItem(manifest, opf.Metadata); ok {
		if data, err := readZip(files, fullPath(opfDir, it.Href)); err == nil {
			book.Cover = data
		}
	}

	return book, nil
}

func readPackage(files map[string]*zip.File) (opfPackage, string, error) {
	var opf opfPackage
	opfPath, err := findOPFPath(files)
	if err != nil {
		return opf, "", err
	}
	doc, err := readZip(files, opfPath)
	if err != nil {
		return opf, "", fmt.Errorf("read opf: %w", err)
	}
	if err := xml.Unmarshal(doc, &opf); err != nil {
		return opf, "", fmt.Errorf("parse opf: %w", err)
	}
	return opf, path.Dir(opfPath), nil
}

// ChapterPaths reads the package metadata and returns the archive paths in
// the same order as the chapters stored during import.
func ChapterPaths(epubPath string) ([]string, error) {
	archive, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, err
	}
	defer archive.Close()

	opf, dir, err := readPackage(indexZip(&archive.Reader))
	if err != nil {
		return nil, err
	}
	spine, err := chapterItems(opf, manifestByID(opf))
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(spine))
	for _, item := range spine {
		name := fullPath(dir, item.Href)
		if decoded, err := url.PathUnescape(name); err == nil {
			name = strings.ToLower(path.Clean(decoded))
		}
		paths = append(paths, name)
	}
	return paths, nil
}

func manifestByID(opf opfPackage) map[string]opfItem {
	manifest := make(map[string]opfItem, len(opf.Manifest.Items))
	for _, it := range opf.Manifest.Items {
		manifest[it.ID] = it
	}
	return manifest
}

func chapterItems(opf opfPackage, manifest map[string]opfItem) ([]opfItem, error) {
	var chapters []opfItem
	for _, ref := range opf.Spine.ItemRefs {
		it, ok := manifest[ref.IDREF]
		if !ok {
			return nil, fmt.Errorf("spine references missing manifest id %q", ref.IDREF)
		}
		if isXHTML(it) {
			chapters = append(chapters, it)
		}
	}
	return chapters, nil
}

// titleFor resolves a chapter title: nav.xhtml/NCX entry first, then the
// XHTML <title>, then the file basename.
func titleFor(titles map[string]string, full string, doc []byte, href string) string {
	if t := titles[full]; t != "" {
		return t
	}
	if t := htmlTitle(doc); t != "" {
		return t
	}
	base := path.Base(href)
	return strings.TrimSuffix(base, path.Ext(base))
}

// --- container.xml ---

type containerXML struct {
	XMLName   xml.Name           `xml:"container"`
	Rootfiles containerRootfiles `xml:"rootfiles"`
}

type containerRootfiles struct {
	Rootfiles []containerRootfile `xml:"rootfile"`
}

type containerRootfile struct {
	FullPath string `xml:"full-path,attr"`
}

// findOPFPath locates META-INF/container.xml (case-insensitive, any parent)
// and returns the OPF package path it names.
func findOPFPath(files map[string]*zip.File) (string, error) {
	for name := range files {
		if path.Base(name) != "container.xml" {
			continue
		}
		doc, err := readZip(files, name)
		if err != nil {
			return "", fmt.Errorf("read container.xml: %w", err)
		}
		var c containerXML
		if err := xml.Unmarshal(doc, &c); err != nil {
			return "", fmt.Errorf("parse container.xml: %w", err)
		}
		for _, rf := range c.Rootfiles.Rootfiles {
			if rf.FullPath != "" {
				return rf.FullPath, nil
			}
		}
		return "", errors.New("container.xml has no rootfile")
	}
	return "", errors.New("epub missing META-INF/container.xml")
}

// --- OPF ---

type opfPackage struct {
	XMLName  xml.Name    `xml:"package"`
	Metadata opfMetadata `xml:"metadata"`
	Manifest opfManifest `xml:"manifest"`
	Spine    opfSpine    `xml:"spine"`
}

type opfMetadata struct {
	Metas    []opfMeta        `xml:"meta"`
	Elements []opfMetaElement `xml:",any"`
}

type opfMeta struct {
	Name    string `xml:"name,attr"`
	Content string `xml:"content,attr"`
}

type opfMetaElement struct {
	XMLName xml.Name
	Content string `xml:",chardata"`
}

type opfManifest struct {
	Items []opfItem `xml:"item"`
}

type opfItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

type opfSpine struct {
	Toc      string       `xml:"toc,attr"`
	ItemRefs []opfItemRef `xml:"itemref"`
}

type opfItemRef struct {
	IDREF string `xml:"idref,attr"`
}

// metadataValue returns the first non-empty element matching local (e.g. the
// dc:title or dc:creator), ignoring its namespace.
func metadataValue(md opfMetadata, local string) string {
	for _, e := range md.Elements {
		if e.XMLName.Local == local {
			if s := strings.TrimSpace(e.Content); s != "" {
				return s
			}
		}
	}
	return ""
}

func isXHTML(it opfItem) bool {
	if strings.Contains(it.MediaType, "xhtml") {
		return true
	}
	switch strings.ToLower(path.Ext(it.Href)) {
	case ".xhtml", ".html", ".htm":
		return true
	}
	return false
}

func navItem(items []opfItem) (opfItem, bool) {
	for _, it := range items {
		if containsToken(it.Properties, "nav") {
			return it, true
		}
	}
	return opfItem{}, false
}

// ncxItem finds the EPUB2 NCX item by media type, falling back to the spine
// toc attribute.
func ncxItem(opf opfPackage, manifest map[string]opfItem) (opfItem, bool) {
	for _, it := range opf.Manifest.Items {
		if it.MediaType == "application/x-dtbncx+xml" {
			return it, true
		}
	}
	if opf.Spine.Toc != "" {
		if it, ok := manifest[opf.Spine.Toc]; ok {
			return it, true
		}
	}
	return opfItem{}, false
}

// coverItem finds the cover image: the OPF3 manifest item with
// properties="cover-image", or the OPF2 <meta name="cover" content="id">
// reference.
func coverItem(manifest map[string]opfItem, md opfMetadata) (opfItem, bool) {
	for _, it := range manifest {
		if containsToken(it.Properties, "cover-image") {
			return it, true
		}
	}
	for _, m := range md.Metas {
		if m.Name == "cover" && m.Content != "" {
			if it, ok := manifest[m.Content]; ok {
				return it, true
			}
		}
	}
	return opfItem{}, false
}

func containsToken(s, want string) bool {
	for _, tok := range strings.Fields(s) {
		if tok == want {
			return true
		}
	}
	return false
}

// --- NCX ---

type ncxDoc struct {
	XMLName xml.Name  `xml:"ncx"`
	NavMap  ncxNavMap `xml:"navMap"`
}

type ncxNavMap struct {
	NavPoints []ncxNavPoint `xml:"navPoint"`
}

type ncxNavPoint struct {
	NavLabel  ncxNavLabel   `xml:"navLabel"`
	Content   ncxContent    `xml:"content"`
	NavPoints []ncxNavPoint `xml:"navPoint"`
}

type ncxNavLabel struct {
	Text string `xml:"text"`
}

type ncxContent struct {
	Src string `xml:"src,attr"`
}

// parseNCX returns a map of fragment-stripped content src -> navLabel text,
// flattening nested navPoints.
func parseNCX(doc []byte) (map[string]string, error) {
	var n ncxDoc
	if err := xml.Unmarshal(doc, &n); err != nil {
		return nil, err
	}
	titles := make(map[string]string)
	var walk func([]ncxNavPoint)
	walk = func(pts []ncxNavPoint) {
		for _, p := range pts {
			if src := stripFragment(p.Content.Src); src != "" {
				titles[src] = strings.TrimSpace(p.NavLabel.Text)
			}
			walk(p.NavPoints)
		}
	}
	walk(n.NavMap.NavPoints)
	return titles, nil
}

// --- nav.xhtml ---

// parseNavTitles extracts anchor href -> text entries from the table of
// contents <nav epub:type="toc"> of the EPUB3 navigation document. Other nav
// blocks (landmarks, page-list) are ignored. The document must be well-formed
// XML, since EPUB3 nav.xhtml is XHTML.
func parseNavTitles(doc []byte) (map[string]string, error) {
	if err := checkXML(doc); err != nil {
		return nil, err
	}
	z := html.NewTokenizer(bytes.NewReader(doc))
	titles := make(map[string]string)
	inTOC := false
	depth := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			return titles, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			switch tok.Data {
			case "nav":
				if tok.Type == html.SelfClosingTagToken {
					continue
				}
				if inTOC {
					depth++ // nested nav inside the toc; keep counting
				} else if attrVal(tok, "epub:type") == "toc" {
					inTOC = true
					depth = 1
				}
			case "a":
				if inTOC {
					if href := stripFragment(attrVal(tok, "href")); href != "" {
						titles[href] = innerText(z, "a")
					}
				}
			}
		case html.EndTagToken:
			if z.Token().Data == "nav" && inTOC {
				depth--
				if depth == 0 {
					inTOC = false
				}
			}
		}
	}
}

// htmlTitle returns the contents of the first <title> element.
func htmlTitle(doc []byte) string {
	z := html.NewTokenizer(bytes.NewReader(doc))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return ""
		case html.StartTagToken, html.SelfClosingTagToken:
			if z.Token().Data == "title" {
				return innerText(z, "title")
			}
		}
	}
}

func attrVal(tok html.Token, key string) string {
	for _, a := range tok.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// checkXML reports whether doc is well-formed XML.
func checkXML(doc []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(doc))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

// innerText consumes tokens until the named end tag and returns the trimmed
// text content.
func innerText(z *html.Tokenizer, end string) string {
	var sb strings.Builder
	for {
		switch z.Next() {
		case html.TextToken:
			sb.Write(z.Text())
		case html.EndTagToken:
			if z.Token().Data == end {
				return strings.TrimSpace(sb.String())
			}
		case html.ErrorToken:
			return strings.TrimSpace(sb.String())
		}
	}
}

// --- zip helpers ---

// indexZip maps each lowercased, cleaned zip entry name to its file.
func indexZip(zr *zip.Reader) map[string]*zip.File {
	m := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		m[strings.ToLower(path.Clean(f.Name))] = f
	}
	return m
}

func readZip(files map[string]*zip.File, name string) ([]byte, error) {
	f, ok := files[strings.ToLower(path.Clean(name))]
	if !ok {
		return nil, fmt.Errorf("missing zip entry %q", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// fullPath resolves href against the base directory, strips any fragment and
// returns a lowercased, cleaned path for case-insensitive zip lookups.
func fullPath(base, href string) string {
	href = strings.TrimSpace(stripFragment(href))
	if href == "" {
		return ""
	}
	return strings.ToLower(path.Clean(path.Join(base, href)))
}

func stripFragment(href string) string {
	if i := strings.IndexByte(href, '#'); i >= 0 {
		return href[:i]
	}
	return href
}
