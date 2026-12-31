package testing

func newMatcher(matchString func(pat, str string) (bool, error), patterns, name, skips string) *matcher {
	if isBaremetal {
		matchString = fakeMatchString
	}
	return newMatcherGo(matchString, patterns, name, skips)
}
