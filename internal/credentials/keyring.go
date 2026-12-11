package credentials

import (
	"errors"
	"time"

	"github.com/zalando/go-keyring"
)

// EnvNoKeyring=1 bắt buộc dùng file (máy chủ không có giao diện, Secret Service hay treo).
const EnvNoKeyring = "LENVPS_NO_KEYRING"

// keyringTimeout: Secret Service có thể chờ người dùng mở khoá mãi; quá giờ thì coi như không có.
const keyringTimeout = 8 * time.Second

var errKeyringTimeout = errors.New("kho khoá không trả lời")

func (s *Store) keyringOff() bool { return s.Getenv(EnvNoKeyring) == "1" }

func (s *Store) keyringGet(origin string) (string, error) {
	if s.keyringOff() {
		return "", keyring.ErrNotFound
	}
	var v string
	err := withTimeout(func() error {
		var err error
		v, err = keyring.Get(keyringService, origin)
		return err
	})
	return v, err
}

func (s *Store) keyringSet(origin, value string) error {
	if s.keyringOff() {
		return errors.New("kho khoá bị tắt bằng LENVPS_NO_KEYRING")
	}
	return withTimeout(func() error { return keyring.Set(keyringService, origin, value) })
}

func (s *Store) keyringDelete(origin string) error {
	if s.keyringOff() {
		return keyring.ErrNotFound
	}
	return withTimeout(func() error { return keyring.Delete(keyringService, origin) })
}

// withTimeout chạy f trong goroutine riêng; hết giờ thì bỏ (CLI sắp thoát nên không sao).
func withTimeout(f func() error) error {
	done := make(chan error, 1)
	go func() { done <- f() }()
	select {
	case err := <-done:
		return err
	case <-time.After(keyringTimeout):
		return errKeyringTimeout
	}
}
