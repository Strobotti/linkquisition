package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestQuitOnceFocusLeaves_QuitsWhenFocusIsLost(t *testing.T) {
	var onFocusLost func()
	var quits atomic.Int32

	quitOnceFocusLeaves(func(f func()) { onFocusLost = f }, func() { quits.Add(1) }, time.Hour)
	onFocusLost()
	onFocusLost() // a second focus change must not quit twice

	assert.Eventually(t, func() bool { return quits.Load() == 1 }, time.Second, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	assert.Equal(t, int32(1), quits.Load())
}

func TestQuitOnceFocusLeaves_QuitsAfterTimeoutWithoutFocusChange(t *testing.T) {
	var quits atomic.Int32

	quitOnceFocusLeaves(func(func()) {}, func() { quits.Add(1) }, 10*time.Millisecond)

	assert.Eventually(t, func() bool { return quits.Load() == 1 }, time.Second, time.Millisecond)
}

func TestQuitOnceFocusLeaves_TimeoutAfterFocusLossDoesNotQuitAgain(t *testing.T) {
	var onFocusLost func()
	var quits atomic.Int32

	quitOnceFocusLeaves(func(f func()) { onFocusLost = f }, func() { quits.Add(1) }, 30*time.Millisecond)
	onFocusLost()

	time.Sleep(80 * time.Millisecond)
	assert.Equal(t, int32(1), quits.Load())
}
