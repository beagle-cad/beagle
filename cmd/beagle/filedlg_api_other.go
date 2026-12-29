//go:build !windows

package main

import (
	"errors"
	"time"
)

func answerFileDialog(title, path string, timeout time.Duration) error {
	return errors.New("file_dialog: Windows only")
}
