package main

import "os"

func main() {
	start, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	dir, err := os.Open(".")
	if err != nil {
		panic(err)
	}
	defer dir.Close()

	if err := os.Chdir("testdata"); err != nil {
		panic(err)
	}
	moved, err := os.Getwd()
	if err != nil || moved == start {
		panic("Chdir did not move the working directory")
	}

	// A file opened before the change must restore the old directory.
	if err := dir.Chdir(); err != nil {
		panic(err)
	}
	back, err := os.Getwd()
	if err != nil || back != start {
		println("got", back, "want", start)
		panic("File.Chdir did not restore the working directory")
	}

	// A relative name opened here must resolve in the restored directory.
	if f, err := os.Open("testdata"); err != nil {
		panic(err)
	} else {
		f.Close()
	}
	println("done")
}
