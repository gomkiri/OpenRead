package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
)

const maxImageSize = 32 << 20

// Image reads an image relative to the chapter's original XHTML file. It
// opens only the package metadata and the requested entry from the archive.
func Image(epubPath string, chapter int, source string) ([]byte, string, error) {
	ref, err := url.Parse(source)
	if err != nil || ref.Scheme != "" || ref.Host != "" || ref.Path == "" || strings.HasPrefix(ref.Path, "/") {
		return nil, "", os.ErrNotExist
	}

	archive, err := zip.OpenReader(epubPath)
	if err != nil {
		return nil, "", err
	}
	defer archive.Close()
	files := indexZip(&archive.Reader)
	opf, opfDir, err := readPackage(files)
	if err != nil {
		return nil, "", err
	}
	spine, err := chapterItems(opf, manifestByID(opf))
	if err != nil {
		return nil, "", err
	}
	if chapter < 0 || chapter >= len(spine) {
		return nil, "", os.ErrNotExist
	}
	chapterPath := fullPath(opfDir, spine[chapter].Href)
	name := strings.ToLower(path.Join(path.Dir(chapterPath), ref.Path))
	if !path.IsAbs(name) && !strings.HasPrefix(name, "../") && name != ".." {
		if file := files[name]; file != nil && !file.FileInfo().IsDir() && file.UncompressedSize64 <= maxImageSize {
			return readImage(file)
		}
	}
	return nil, "", os.ErrNotExist
}

func readImage(file *zip.File) ([]byte, string, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, "", err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxImageSize+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxImageSize {
		return nil, "", os.ErrNotExist
	}
	mediaType := ImageType(data)
	if mediaType == "" {
		return nil, "", fmt.Errorf("unsupported EPUB image: %w", os.ErrNotExist)
	}
	return data, mediaType, nil
}

// ImageType identifies raster images by content and recognizes the SVG root
// element, which http.DetectContentType cannot distinguish from generic XML.
func ImageType(data []byte) string {
	mediaType := http.DetectContentType(data)
	if strings.HasPrefix(mediaType, "image/") {
		return mediaType
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err != nil {
			return ""
		}
		if root, ok := token.(xml.StartElement); ok {
			if root.Name.Local == "svg" && root.Name.Space == "http://www.w3.org/2000/svg" {
				return "image/svg+xml"
			}
			return ""
		}
	}
}
