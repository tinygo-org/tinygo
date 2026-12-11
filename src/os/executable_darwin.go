//go:build darwin

package os

// via runtime because we need argc/argv ptrs
func runtime_executable_path() string

// The working directory at init, before the program can call Chdir.
var initCwd, initCwdErr = Getwd()

func Executable() (string, error) {
	p := runtime_executable_path()
	if p != "" && p[0] == '/' {
		// absolute path
		return p, nil
	}
	if initCwdErr != nil {
		return "", initCwdErr
	}
	if len(p) > 2 && p[:2] == "./" {
		p = p[2:]
	}
	return joinPath(initCwd, p), nil
}
