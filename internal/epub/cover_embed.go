package epub

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	manifestCloseRE  = regexp.MustCompile(`(?i)</manifest\s*>`)
	metadataCloseRE  = regexp.MustCompile(`(?i)</metadata\s*>`)
	packageTagRE     = regexp.MustCompile(`(?i)<package\s[^>]*>`)
	versionValueRE   = regexp.MustCompile(`(?i)\bversion\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	coverMetaTagRE   = regexp.MustCompile(`(?i)<meta\s[^>]*\bname\s*=\s*(?:"cover"|'cover')[^>]*>`)
	itemTagRE        = regexp.MustCompile(`(?i)<item\s[^>]*>`)
	itemIDAttrRE     = regexp.MustCompile(`(?i)\bid\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	propertiesAttrRE = regexp.MustCompile(`(?i)\s+properties\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	srcAttrRE        = regexp.MustCompile(`(?i)(\bsrc\s*=\s*)(["'])([^"']*)(["'])`)
)

// RebuildWithCover é o Rebuild do download com uma capa escolhida pelo usuário:
// capas JPEG/PNG existentes são substituídas no mesmo slot (convertendo o
// formato quando preciso); EPUBs sem capa ganham o item no OPF.
func RebuildWithCover(srcPath string, translations map[string]string, language string,
	cover []byte, coverMIME string, out io.Writer) error {
	if len(cover) == 0 {
		return Rebuild(srcPath, translations, language, out)
	}
	reader, files, err := openZip(srcPath)
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()

	plan, err := planCover(files, cover, coverMIME)
	if err != nil {
		return err
	}
	if err := applyLanguageToPlan(files, &plan, language); err != nil {
		return err
	}
	return writeRebuiltEPUB(reader, plan, translations, out)
}

func planCover(files map[string]*zip.File, cover []byte, coverMIME string) (rewritePlan, error) {
	opfPath, err := findOPF(files)
	if err != nil {
		return rewritePlan{}, err
	}
	opf, err := readFile(files[opfPath])
	if err != nil {
		return rewritePlan{}, err
	}
	normalized := normalizeCoverMIME(coverMIME)
	if normalized != "image/jpeg" && normalized != "image/png" {
		return rewritePlan{}, fmt.Errorf("mime de capa não suportado: %q", coverMIME)
	}
	existingPath, existingMIME, coverErr := locateCover(files)
	if coverErr == nil && isRasterCoverMIME(existingMIME) {
		converted, err := encodeCoverAs(cover, normalized, normalizeCoverMIME(existingMIME))
		if err != nil {
			return rewritePlan{}, err
		}
		return rewritePlan{overrides: map[string][]byte{existingPath: converted}}, nil
	}
	return injectCover(files, opfPath, opf, cover, normalized, existingPath, coverErr == nil)
}

func normalizeCoverMIME(mime string) string {
	normalized := strings.ToLower(strings.TrimSpace(mime))
	if index := strings.Index(normalized, ";"); index >= 0 {
		normalized = strings.TrimSpace(normalized[:index])
	}
	if normalized == "image/jpg" {
		return "image/jpeg"
	}
	return normalized
}

func isRasterCoverMIME(mime string) bool {
	normalized := normalizeCoverMIME(mime)
	return normalized == "image/jpeg" || normalized == "image/png"
}

func encodeCoverAs(data []byte, sourceMIME, targetMIME string) ([]byte, error) {
	if sourceMIME == targetMIME {
		return data, nil
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("ler nova capa %s: %w", sourceMIME, err)
	}
	var buffer bytes.Buffer
	switch targetMIME {
	case "image/jpeg":
		err = jpeg.Encode(&buffer, decoded, &jpeg.Options{Quality: 90})
	case "image/png":
		err = png.Encode(&buffer, decoded)
	default:
		return nil, fmt.Errorf("formato de capa não suportado: %s", targetMIME)
	}
	if err != nil {
		return nil, fmt.Errorf("converter capa para %s: %w", targetMIME, err)
	}
	return buffer.Bytes(), nil
}

func injectCover(files map[string]*zip.File, opfPath, opf string, cover []byte,
	coverMIME, oldCoverPath string, hasOldCover bool) (rewritePlan, error) {
	ext := ".jpg"
	if coverMIME == "image/png" {
		ext = ".png"
	}
	coverPath := uniqueCoverZipPath(files, opfPath, ext)
	coverID := uniqueManifestID(opf)
	updatedOPF := stripCoverImageProperties(opf)
	item := newCoverManifestItem(coverID, path.Base(coverPath), coverMIME, isEPUB2OPF(opf))
	var err error
	updatedOPF, err = insertManifestItem(updatedOPF, item)
	if err != nil {
		return rewritePlan{}, err
	}
	updatedOPF, err = setCoverMeta(updatedOPF, coverID)
	if err != nil {
		return rewritePlan{}, err
	}
	plan := rewritePlan{
		overrides: map[string][]byte{opfPath: []byte(updatedOPF)},
		additions: []zipAddition{{name: coverPath, data: cover}},
	}
	if hasOldCover && oldCoverPath != "" {
		rewriteCoverPages(files, &plan, oldCoverPath, coverPath)
	}
	return plan, nil
}

func uniqueCoverZipPath(files map[string]*zip.File, opfPath, ext string) string {
	dir := path.Dir(opfPath)
	if dir == "." {
		dir = ""
	}
	for index := 1; ; index++ {
		name := "epub-translator-cover" + ext
		if index > 1 {
			name = fmt.Sprintf("epub-translator-cover-%d%s", index, ext)
		}
		if dir != "" {
			name = dir + "/" + name
		}
		if _, exists := files[name]; !exists {
			return name
		}
	}
}

func uniqueManifestID(opf string) string {
	used := map[string]bool{}
	for _, tag := range itemTagRE.FindAllString(opf, -1) {
		if id := firstSubmatch(itemIDAttrRE, tag); id != "" {
			used[id] = true
		}
	}
	if !used["epub-translator-cover"] {
		return "epub-translator-cover"
	}
	for index := 2; ; index++ {
		candidate := fmt.Sprintf("epub-translator-cover-%d", index)
		if !used[candidate] {
			return candidate
		}
	}
}

func isEPUB2OPF(opf string) bool {
	version := firstSubmatch(versionValueRE, packageTagRE.FindString(opf))
	return strings.HasPrefix(strings.TrimSpace(version), "2")
}

func newCoverManifestItem(id, href, mime string, epub2 bool) string {
	properties := ` properties="cover-image"`
	if epub2 {
		properties = ""
	}
	return fmt.Sprintf(`<item id="%s" href="%s" media-type="%s"%s/>`, id, href, mime, properties)
}

func stripCoverImageProperties(opf string) string {
	return itemTagRE.ReplaceAllStringFunc(opf, stripCoverProperty)
}

func stripCoverProperty(tag string) string {
	loc := propertiesAttrRE.FindStringSubmatchIndex(tag)
	if loc == nil {
		return tag
	}
	valueStart, valueEnd := loc[2], loc[3]
	if loc[2] < 0 {
		valueStart, valueEnd = loc[4], loc[5]
	}
	kept := make([]string, 0, 2)
	removed := false
	for _, token := range strings.Fields(tag[valueStart:valueEnd]) {
		if strings.EqualFold(token, "cover-image") {
			removed = true
			continue
		}
		kept = append(kept, token)
	}
	if !removed {
		return tag
	}
	if len(kept) == 0 {
		return tag[:loc[0]] + tag[loc[1]:]
	}
	return tag[:valueStart] + strings.Join(kept, " ") + tag[valueEnd:]
}

func insertManifestItem(opf, item string) (string, error) {
	loc := manifestCloseRE.FindStringIndex(opf)
	if loc == nil {
		return "", fmt.Errorf("OPF sem </manifest>")
	}
	return opf[:loc[0]] + item + opf[loc[0]:], nil
}

func setCoverMeta(opf, id string) (string, error) {
	meta := fmt.Sprintf(`<meta name="cover" content="%s"/>`, id)
	if loc := coverMetaTagRE.FindStringIndex(opf); loc != nil {
		return opf[:loc[0]] + meta + opf[loc[1]:], nil
	}
	loc := metadataCloseRE.FindStringIndex(opf)
	if loc == nil {
		return "", fmt.Errorf("OPF sem </metadata>")
	}
	return opf[:loc[0]] + meta + opf[loc[0]:], nil
}

func rewriteCoverPages(files map[string]*zip.File, plan *rewritePlan, oldPath, newPath string) {
	for name, file := range files {
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".xhtml") && !strings.HasSuffix(lower, ".html") {
			continue
		}
		if !strings.Contains(strings.ToLower(path.Base(name)), "cover") {
			continue
		}
		content, err := readFile(file)
		if err != nil {
			continue
		}
		rewritten, changed := rewriteCoverImageRefs(content, name, oldPath, newPath)
		if changed {
			plan.overrides[name] = []byte(rewritten)
		}
	}
}

func rewriteCoverImageRefs(content, pagePath, oldZipPath, newZipPath string) (string, bool) {
	changed := false
	updated := imgTagRE.ReplaceAllStringFunc(content, func(tag string) string {
		loc := srcAttrRE.FindStringSubmatchIndex(tag)
		if loc == nil {
			return tag
		}
		src := tag[loc[6]:loc[7]]
		if resolveZipPath(path.Dir(pagePath), src) != oldZipPath {
			return tag
		}
		changed = true
		return tag[:loc[6]] + relativeZipHref(pagePath, newZipPath) + tag[loc[7]:]
	})
	return updated, changed
}

func relativeZipHref(fromFile, target string) string {
	rel, err := filepath.Rel(path.Dir(fromFile), target)
	if err != nil {
		return path.Base(target)
	}
	return filepath.ToSlash(rel)
}

func firstSubmatch(re *regexp.Regexp, content string) string {
	match := re.FindStringSubmatch(content)
	if match == nil {
		return ""
	}
	for _, group := range match[1:] {
		if group != "" {
			return group
		}
	}
	return ""
}
