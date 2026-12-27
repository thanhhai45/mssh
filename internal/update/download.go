package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const copyBufferSize = 32 * 1024

var stallLimit = 30 * time.Second

type meter struct {
	done   int64
	stall  *time.Timer
	report func(done int64)
}

func (meter *meter) Write(chunk []byte) (int, error) {
	meter.stall.Reset(stallLimit)
	meter.done += int64(len(chunk))
	meter.report(meter.done)
	return len(chunk), nil
}

func get(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "mssh")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return nil, fmt.Errorf("the download server answered %s", response.Status)
	}
	return response, nil
}

func fetch(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	response, err := get(ctx, client, url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("the download server sent more than expected")
	}
	return body, nil
}

func download(
	ctx context.Context,
	client *http.Client,
	url string,
	file File,
	directory string,
	progress func(done int64),
) (string, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stall := time.AfterFunc(stallLimit, func() { cancel(errors.New("the download stopped responding")) })
	defer stall.Stop()

	destination := filepath.Join(directory, file.Name)
	err := save(ctx, client, url, file, destination, &meter{stall: stall, report: progress})
	if err != nil {
		_ = os.Remove(destination)
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		return "", err
	}
	return destination, nil
}

func save(ctx context.Context, client *http.Client, url string, file File, destination string, meter *meter) error {
	response, err := get(ctx, client, url)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()

	output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	body := struct{ io.Reader }{io.LimitReader(response.Body, file.Size+1)}
	written, err := io.CopyBuffer(io.MultiWriter(output, hash, meter), body, make([]byte, copyBufferSize))
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	switch {
	case err != nil:
		return err
	case written != file.Size:
		return fmt.Errorf("the download is not the expected %d bytes", file.Size)
	case !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), file.SHA256):
		return errors.New("the download does not match its checksum")
	}
	return nil
}
