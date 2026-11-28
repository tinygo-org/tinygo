package main

import (
	"embed"
	"io"
	"strings"
)

//go:embed a hello.txt
var files embed.FS

//go:embed api api-v2 v1 v1.1 root.txt
var sortedFiles embed.FS

var (
	//go:embed "hello.*"
	helloString string

	//go:embed hello.txt
	helloBytes []byte
)

// A test to check that hidden files are not included when matching a directory.
//go:embed a/b/.hidden
var hidden string

// A test to check that hidden files ARE included when using "all:" prefix.
//go:embed all:a
var allFiles embed.FS

var helloStringBytes = []byte(helloString)

func main() {
	println("string:", strings.TrimSpace(helloString))
	println("bytes:", strings.TrimSpace(string(helloBytes)))
	println("[]byte(string):", strings.TrimSpace(string(helloStringBytes)))
	println("files:")
	readFiles(".", files)
	println("all:a files (should include .hidden):")
	readFiles(".", allFiles)
	for _, dir := range []string{".", "api", "api-v2", "v1", "v1.1"} {
		println("sorted files:", dir)
		entries, err := sortedFiles.ReadDir(dir)
		if err != nil {
			println(err.Error())
			continue
		}
		for _, entry := range entries {
			println("-", entry.Name(), entry.IsDir())
		}
	}
	for _, name := range []string{"api/index.html", "api-v2/index.html", "v1/a.txt", "v1.1/b.txt", "root.txt"} {
		data, err := sortedFiles.ReadFile(name)
		if err != nil {
			println(err.Error())
		} else {
			println("ReadFile:", name, strings.TrimSpace(string(data)))
		}
		file, err := sortedFiles.Open(name)
		if err != nil {
			println(err.Error())
			continue
		}
		data, err = io.ReadAll(file)
		if err != nil {
			println(err.Error())
		} else {
			println("Open:", name, strings.TrimSpace(string(data)))
		}
		if err := file.Close(); err != nil {
			println(err.Error())
		}
	}
}

func readFiles(dir string, fs embed.FS) {
	entries, err := fs.ReadDir(dir)
	if err != nil {
		println(err.Error())
		return
	}
	for _, entry := range entries {
		entryPath := entry.Name()
		if dir != "." {
			entryPath = dir + "/" + entryPath
		}
		println("-", entryPath)
		if entry.IsDir() {
			readFiles(entryPath, fs)
		}
	}
}
