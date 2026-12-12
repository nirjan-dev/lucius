package usage

// Request is one model call inside a Session, with its tokens and cost.
type Request struct {
	Model      string
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	Cost       NanoUSD // API-equivalent, as the harness priced it
}

type Requests []Request
