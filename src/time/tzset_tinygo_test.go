package time

func init() {
	// export_test.go points Tzset at the wrapper, which fails until a zone
	// is loaded.
	Tzset = tzsetGo
}
