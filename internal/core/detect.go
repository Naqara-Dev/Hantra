package core

import "hantra/internal/detect"

func detectSafe(dir string) (*detect.Result, error) {
	if !dirExists(dir) {
		return nil, nil
	}
	return detect.Detect(dir)
}
