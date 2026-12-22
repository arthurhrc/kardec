package sign

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ErrEncrypted is returned by Apply when the input PDF is encrypted.
// The appended signature objects would have to be encrypted with the
// document key, which Apply does not have.
var ErrEncrypted = errors.New("sign: encrypted PDFs cannot be signed; render without SetEncryption")

// pdfFile is the minimal random-access view of a PDF that an
// incremental update needs: where each object currently lives and what
// the newest trailer says. Objects are located through the xref chain
// rather than by scanning for "N 0 obj", which can match compressed
// stream data or a stale revision.
type pdfFile struct {
	data      []byte
	offsets   map[int]int // object ID -> offset of its newest revision
	trailer   string      // newest trailer dictionary, including << >>
	startXref int
}

func parsePDF(data []byte) (*pdfFile, error) {
	start, err := findLastStartXref(data)
	if err != nil {
		return nil, err
	}
	f := &pdfFile{data: data, offsets: map[int]int{}, startXref: start}
	seen := map[int]bool{}
	for at := start; ; {
		if seen[at] {
			return nil, errors.New("xref chain loops")
		}
		seen[at] = true
		trailer, err := f.readXrefSection(at)
		if err != nil {
			return nil, err
		}
		if f.trailer == "" {
			f.trailer = trailer
		}
		prev, ok := dictInt(trailer, "Prev")
		if !ok {
			return f, nil
		}
		at = prev
	}
}

// findLastStartXref returns the offset stored after the last
// `startxref` keyword.
func findLastStartXref(data []byte) (int, error) {
	idx := bytes.LastIndex(data, []byte("startxref"))
	if idx < 0 {
		return 0, errors.New("startxref not found")
	}
	fields := bytes.Fields(data[idx+len("startxref"):])
	if len(fields) == 0 {
		return 0, errors.New("no offset after startxref")
	}
	v, err := strconv.Atoi(string(fields[0]))
	if err != nil {
		return 0, fmt.Errorf("bad startxref offset: %w", err)
	}
	return v, nil
}

// readXrefSection records the entries of the xref table at off, keeping
// any newer entry already known, and returns the trailer that follows.
func (f *pdfFile) readXrefSection(off int) (string, error) {
	if off < 0 || off >= len(f.data) || !bytes.HasPrefix(f.data[off:], []byte("xref")) {
		return "", fmt.Errorf("no xref table at offset %d (xref streams are not supported)", off)
	}
	rest := f.data[off+len("xref"):]
	end := bytes.Index(rest, []byte("trailer"))
	if end < 0 {
		return "", errors.New("trailer not found")
	}
	fields := strings.Fields(string(rest[:end]))
	for i := 0; i+1 < len(fields); {
		first, err1 := strconv.Atoi(fields[i])
		count, err2 := strconv.Atoi(fields[i+1])
		i += 2
		if err1 != nil || err2 != nil || count < 0 || count > (len(fields)-i)/3 {
			return "", errors.New("malformed xref subsection")
		}
		for n := 0; n < count; n, i = n+1, i+3 {
			at, err := strconv.Atoi(fields[i])
			if err != nil {
				return "", errors.New("malformed xref entry")
			}
			if _, known := f.offsets[first+n]; !known && fields[i+2] == "n" {
				f.offsets[first+n] = at
			}
		}
	}
	return balancedDict(rest[end:])
}

// object returns the dictionary body of a non-stream indirect object.
func (f *pdfFile) object(id int) (string, error) {
	off, ok := f.offsets[id]
	header := []byte(fmt.Sprintf("%d 0 obj", id))
	if !ok || off < 0 || off >= len(f.data) || !bytes.HasPrefix(f.data[off:], header) {
		return "", fmt.Errorf("object %d not found", id)
	}
	body, err := balancedDict(f.data[off+len(header):])
	if err != nil {
		return "", fmt.Errorf("object %d: %w", id, err)
	}
	return body, nil
}

// firstPage walks the page tree down to the first leaf.
func (f *pdfFile) firstPage(catalog string) (int, error) {
	id, ok := dictRef(catalog, "Pages")
	if !ok {
		return 0, errors.New("catalog has no /Pages")
	}
	for depth := 0; depth < 32; depth++ {
		body, err := f.object(id)
		if err != nil {
			return 0, err
		}
		kids := regexp.MustCompile(`/Kids\s*\[\s*(\d+)\s+\d+\s+R`).FindStringSubmatch(body)
		if kids == nil {
			return id, nil
		}
		if id, err = strconv.Atoi(kids[1]); err != nil {
			return 0, err
		}
	}
	return 0, errors.New("page tree too deep")
}

// balancedDict returns the first `<<...>>` in data, honouring nested
// dictionaries and skipping string contents.
func balancedDict(data []byte) (string, error) {
	open := bytes.Index(data, []byte("<<"))
	if open < 0 {
		return "", errors.New("dictionary not found")
	}
	depth := 0
	for i := open; i < len(data); i++ {
		switch data[i] {
		case '(':
			i = skipLiteralString(data, i)
		case '<':
			if i+1 < len(data) && data[i+1] == '<' {
				depth++
				i++
			}
		case '>':
			if i+1 < len(data) && data[i+1] == '>' && depth > 0 {
				depth--
				i++
				if depth == 0 {
					return string(data[open : i+1]), nil
				}
			}
			// A single '>' closes a hex string; nothing to track.
		}
	}
	return "", errors.New("dictionary not terminated")
}

// skipLiteralString returns the index of the parenthesis closing the
// literal string that opens at i.
func skipLiteralString(data []byte, i int) int {
	depth := 0
	for ; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return i
}

func dictInt(dict, key string) (int, bool) {
	m := regexp.MustCompile(`/` + key + `\s+(\d+)`).FindStringSubmatch(dict)
	if m == nil {
		return 0, false
	}
	v, err := strconv.Atoi(m[1])
	return v, err == nil
}

func dictRef(dict, key string) (int, bool) {
	m := regexp.MustCompile(`/` + key + `\s+(\d+)\s+\d+\s+R`).FindStringSubmatch(dict)
	if m == nil {
		return 0, false
	}
	v, err := strconv.Atoi(m[1])
	return v, err == nil
}

// appendToArray adds ref to the array stored under key, creating the
// entry when the dictionary does not have one.
func appendToArray(dict, key, ref string) string {
	loc := regexp.MustCompile(`/` + key + `\s*\[[^\]]*`).FindStringIndex(dict)
	if loc != nil {
		return dict[:loc[1]] + " " + ref + dict[loc[1]:]
	}
	return setEntry(dict, key, "["+ref+"]")
}

// setEntry inserts `/key value` before the closing `>>` of dict.
func setEntry(dict, key, value string) string {
	end := strings.LastIndex(dict, ">>")
	return dict[:end] + " /" + key + " " + value + " " + dict[end:]
}
