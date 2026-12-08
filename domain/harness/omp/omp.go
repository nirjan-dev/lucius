package omp

import (
	"io/fs"

	"github.com/nirjan-dev/lucius/domain/usage"
)

func Report(sessions fs.FS) (usage.Report, error) {
	return usage.Report{}, nil
}
