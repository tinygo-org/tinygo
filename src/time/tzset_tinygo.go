package time

import "sync"

// tzsetFunc is only set once a zone is loaded, so programs that never load
// one do not link the TZ rule parser.
var (
	tzsetFunc func(s string, lastTxSec, sec int64) (name string, offset int, start, end int64, isDST, ok bool)
	tzsetOnce sync.Once
)

func tzset(s string, lastTxSec, sec int64) (name string, offset int, start, end int64, isDST, ok bool) {
	if tzsetFunc == nil {
		return "", 0, 0, 0, false, false
	}
	return tzsetFunc(s, lastTxSec, sec)
}

// LoadLocationFromTZData returns a new [Location] with the given name
// initialized from the IANA Time Zone database-formatted data.
func LoadLocationFromTZData(name string, data []byte) (*Location, error) {
	tzsetOnce.Do(func() { tzsetFunc = tzsetGo })
	return loadLocationFromTZData(name, data)
}
