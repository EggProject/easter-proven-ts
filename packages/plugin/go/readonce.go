package main

import (
	"sync"

	shimtspath "github.com/microsoft/typescript-go/shim/tspath"
	shimvfs "github.com/microsoft/typescript-go/shim/vfs"
	"github.com/samchon/ttsc/packages/ttsc/driver"
)

// readOnceFiles gives every text as it was read first. The build loads two programs, and
// JavaScript may be written only from what the first one proved, also when somebody
// changes a file between the two. The file system of ttsc below it keeps every other
// answer, such as the files of a folder, but reads a text again.
type readOnceFiles struct {
	shimvfs.FS

	texts map[shimtspath.RootedFilePath]readText
	// TypeScript reads several files at the same time.
	lock sync.Mutex
}

// readText is the answer to the question for a text.
type readText struct {
	text   string
	isRead bool
}

func newReadOnceFiles() *readOnceFiles {
	return &readOnceFiles{FS: driver.DefaultFS(), texts: map[shimtspath.RootedFilePath]readText{}, lock: sync.Mutex{}}
}

// ReadFile returns the text of a file.
func (files *readOnceFiles) ReadFile(name shimtspath.RootedFilePath) (string, bool) {
	files.lock.Lock()
	answer, found := files.texts[name]
	files.lock.Unlock()

	if found {
		return answer.text, answer.isRead
	}

	text, isRead := files.FS.ReadFile(name)

	files.lock.Lock()
	defer files.lock.Unlock()

	// When two read the same file at the same time, the first answer counts for both.
	if answer, found = files.texts[name]; !found {
		answer = readText{text: text, isRead: isRead}
		files.texts[name] = answer
	}

	return answer.text, answer.isRead
}
