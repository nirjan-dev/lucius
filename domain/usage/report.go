// Package usage is the report's vocabulary: what Lucius tells a user about
// requests and tokens, independent of how the report is delivered.
package usage

// ModelTotals is one model's summed requests and tokens, as the report shows them.
type ModelTotals struct {
	Model      string
	Requests   int
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// Report is what a user learns from Lucius, whichever way it is delivered.
type Report struct {
	Models []ModelTotals
}
