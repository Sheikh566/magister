// Package content holds the lesson texts. They are embedded so the binary can
// show them from any working directory.
package content

import (
	"embed"
	"path"
)

//go:embed */*.md
var files embed.FS

// Lesson returns the markdown text of one lesson.
func Lesson(courseID, lessonID string) ([]byte, bool) {
	data, err := files.ReadFile(path.Join(courseID, lessonID+".md"))
	return data, err == nil
}
