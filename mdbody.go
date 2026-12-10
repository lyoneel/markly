package markly

import (
	"errors"
	"fmt"
	"strings"
)

// Body lines use absolute 1-based file line numbers: line 1 is the
// first line of the file, including the frontmatter delimiters. This
// matches anchor conventions where a stored line number identifies a
// position in the whole file, not in the body alone.

// ensureBodyLoaded makes sure the content is parsed before any body
// mutation runs.
func (md *MDFile) ensureBodyLoaded() error {
	if md.content != nil {
		return nil
	}
	lazy := md.lazyContent
	md.lazyContent = false
	defer func() { md.lazyContent = lazy }()
	return md.LoadContent()
}

// bodyLines splits the body into lines.
func (md *MDFile) bodyLines() []string {
	if md.content == nil {
		return nil
	}
	if md.content.RawBody == "" {
		return []string{}
	}
	return strings.Split(md.content.RawBody, "\n")
}

// applyBodyLines joins the lines back into the body and rebuilds the
// heading list from that text. The previous list described the body
// before the edit.
func (md *MDFile) applyBodyLines(lines []string) {
	md.content.RawBody = strings.Join(lines, "\n")
	md.content.Headings = md.headingsFromBody(md.content.RawBody)
}

// frontmatterLineCount returns the number of file lines occupied by
// the frontmatter block including delimiters, plus the separating
// blank line Serialize inserts after it. Returns 0 when there is no
// frontmatter. When the metadata cannot be serialized, the block is
// counted as empty; Render and Save report that error.
func (md *MDFile) frontmatterLineCount() int {
	if md.metadata == nil || len(md.metadata.data) == 0 || md.Type == "" {
		return 0
	}
	lines, _ := md.serializeMetadata()
	// opening delimiter + metadata lines + closing delimiter + blank line
	return len(lines) + 3
}

// AppendLine adds a line at the end of the body.
func (md *MDFile) AppendLine(line string) error {
	if err := checkSingleLine("line", line); err != nil {
		return err
	}
	if err := md.ensureBodyLoaded(); err != nil {
		return err
	}
	lines := md.bodyLines()
	lines = append(lines, line)
	md.applyBodyLines(lines)
	return nil
}

// lineToBodyIdx converts an absolute file line number to a body-relative
// index. With frontmatter, the block plus its blank separator occupies
// frontmatterLineCount lines; without frontmatter, body line 0 is file
// line 1.
func (md *MDFile) lineToBodyIdx(line int) int {
	if fm := md.frontmatterLineCount(); fm > 0 {
		return line - fm
	}
	return line - 1
}

// bodyIdxToFileLine converts a body-relative index back to an absolute
// file line number (inverse of lineToBodyIdx).
func (md *MDFile) bodyIdxToFileLine(bodyIdx int) int {
	if fm := md.frontmatterLineCount(); fm > 0 {
		return fm + bodyIdx
	}
	return bodyIdx + 1
}

// InsertLine inserts text before the given absolute file line number.
// InsertLine(len+1) appends at the end, matching ly-datum behavior
// where line numbers point at existing lines.
func (md *MDFile) InsertLine(line int, text string) error {
	if err := checkSingleLine("text", text); err != nil {
		return err
	}
	if err := md.ensureBodyLoaded(); err != nil {
		return err
	}
	lines := md.bodyLines()
	bodyIdx := md.lineToBodyIdx(line)
	if bodyIdx < 0 || bodyIdx > len(lines) {
		return fmt.Errorf("line %d out of range", line)
	}
	updated := append([]string{}, lines[:bodyIdx]...)
	updated = append(updated, text)
	updated = append(updated, lines[bodyIdx:]...)
	md.applyBodyLines(updated)
	return nil
}

// RemoveLine removes the line at the given absolute file line number.
func (md *MDFile) RemoveLine(line int) error {
	if err := md.ensureBodyLoaded(); err != nil {
		return err
	}
	lines := md.bodyLines()
	bodyIdx := md.lineToBodyIdx(line)
	if bodyIdx < 0 || bodyIdx >= len(lines) {
		return fmt.Errorf("line %d out of range", line)
	}
	updated := append([]string{}, lines[:bodyIdx]...)
	updated = append(updated, lines[bodyIdx+1:]...)
	md.applyBodyLines(updated)
	return nil
}

// SetBody replaces the whole body text and rebuilds the heading list
// from it.
func (md *MDFile) SetBody(body string) {
	if md.content == nil {
		md.content = &MDContent{}
	}
	md.content.RawBody = body
	md.content.Headings = md.headingsFromBody(body)
}

// headingsFromBody is the heading list of a body, in read order. Line
// numbers are 1-based within the body. A heading inside a fence is kept
// unless the file was opened fence-aware.
func (md *MDFile) headingsFromBody(body string) []*MDHeading {
	if body == "" {
		return []*MDHeading{}
	}
	lines := strings.Split(body, "\n")
	headings := make([]*MDHeading, 0)
	var current *MDHeading
	fenced := false
	for i, line := range lines {
		lineNo := i + 1
		if md.isFenceLine(line) {
			fenced = !fenced
			if current != nil {
				current.ToLine = lineNo
			}
			continue
		}
		if md.fenceAware && fenced {
			if current != nil {
				current.ToLine = lineNo
			}
			continue
		}
		if level, text := md.isHeading(line); level > 0 {
			current = &MDHeading{
				Level:    level,
				Text:     strings.TrimSpace(text),
				FromLine: lineNo,
				ToLine:   lineNo,
			}
			headings = append(headings, current)
			continue
		}
		if current != nil {
			current.ToLine = lineNo
		}
	}
	return headings
}

// lineAt returns the body-relative index of an absolute file line
// number, or an error when out of range.
func (md *MDFile) lineAt(line int) (int, error) {
	lines := md.bodyLines()
	bodyIdx := md.lineToBodyIdx(line)
	if bodyIdx < 0 || bodyIdx >= len(lines) {
		return 0, fmt.Errorf("line %d out of range", line)
	}
	return bodyIdx, nil
}

// ErrMultilineText reports text with a line break (\n or \r) passed to
// an API that writes a single line: AppendLine, InsertLine,
// SetSectionHeading, SetSectionBullet, InsertLineUnderHeading,
// SetFirstHeading, and RewriteCheckboxTitle. Rejecting it keeps edits
// from adding lines the caller did not ask for, such as a frontmatter
// block. Use SetBody to replace the body with multi-line text.
var ErrMultilineText = errors.New("text must be a single line")

// checkSingleLine returns an error wrapping ErrMultilineText when s
// contains a line break.
func checkSingleLine(what, s string) error {
	if strings.ContainsAny(s, "\r\n") {
		return fmt.Errorf("%w: %s %q", ErrMultilineText, what, s)
	}
	return nil
}
