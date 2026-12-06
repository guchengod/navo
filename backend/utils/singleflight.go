package utils

import (
	"errors"
	"sync"
	"time"
)

// ErrWaitTimeout 表示等待同 key 的前一个调用超时。
var ErrWaitTimeout = errors.New("singleflight: wait timeout")

type sfCall struct {
	done chan struct{}
	err  error
}

var (
	sfMu    sync.Mutex
	sfInRun = map[string]*sfCall{}
)

// Do deduplicates concurrent calls that share the same key: the first caller
// runs fn, the others wait for it and reuse its error. shared reports whether
// the result came from another caller's execution.
func Do(key string, fn func() error) (shared bool, err error) {
	return DoTimeout(key, 0, fn)
}

// DoTimeout 同 Do，但等待方最多等 wait（0 表示一直等），超时返回 ErrWaitTimeout。
func DoTimeout(key string, wait time.Duration, fn func() error) (shared bool, err error) {
	sfMu.Lock()
	if c, ok := sfInRun[key]; ok {
		sfMu.Unlock()
		if wait <= 0 {
			<-c.done
			return true, c.err
		}
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-c.done:
			return true, c.err
		case <-timer.C:
			return true, ErrWaitTimeout
		}
	}
	c := &sfCall{done: make(chan struct{})}
	sfInRun[key] = c
	sfMu.Unlock()

	defer func() {
		c.err = err
		sfMu.Lock()
		delete(sfInRun, key)
		sfMu.Unlock()
		close(c.done)
	}()

	return false, fn()
}
