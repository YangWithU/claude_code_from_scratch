package main

import "testing"

func TestLineBuffer_InsertAndCursorMove(t *testing.T) {
	b := newLineBuffer()
	b.Insert('a')
	b.Insert('b')
	b.Insert('c')

	if got := b.String(); got != "abc" {
		t.Fatalf("expected abc, got %q", got)
	}

	b.MoveLeft()
	b.MoveLeft()
	b.Insert('X')

	if got := b.String(); got != "aXbc" {
		t.Fatalf("expected aXbc, got %q", got)
	}
}

func TestLineBuffer_BackspaceAtMiddle(t *testing.T) {
	b := newLineBuffer()
	for _, r := range "hello" {
		b.Insert(r)
	}

	b.MoveLeft()
	b.MoveLeft()
	b.Backspace()

	if got := b.String(); got != "helo" {
		t.Fatalf("expected helo, got %q", got)
	}
}

func TestLineBuffer_Bounds(t *testing.T) {
	b := newLineBuffer()
	b.Backspace()
	b.MoveLeft()

	b.Insert('你')
	b.Insert('好')

	b.MoveRight()
	b.MoveRight()
	b.MoveRight()
	b.Insert('!')

	if got := b.String(); got != "你好!" {
		t.Fatalf("expected 你好!, got %q", got)
	}
}

func TestLineBuffer_TailDisplayWidthWithChinese(t *testing.T) {
	b := newLineBuffer()
	for _, r := range "你a好" {
		b.Insert(r)
	}

	b.MoveLeft()
	b.MoveLeft()

	if got := b.tailDisplayWidth(); got != 3 {
		t.Fatalf("expected tail width 3, got %d", got)
	}
}

func TestLineBuffer_BackspaceEmojiZWJCluster(t *testing.T) {
	b := newLineBuffer()
	for _, r := range "A👨‍👩‍👧‍👦B" {
		b.Insert(r)
	}

	b.MoveLeft()
	b.Backspace()

	if got := b.String(); got != "AB" {
		t.Fatalf("expected AB, got %q", got)
	}
}

func TestLineBuffer_BackspaceCombiningCluster(t *testing.T) {
	b := newLineBuffer()
	for _, r := range "e\u0301x" {
		b.Insert(r)
	}

	b.MoveLeft()
	b.Backspace()

	if got := b.String(); got != "x" {
		t.Fatalf("expected x, got %q", got)
	}
}

func TestLineBuffer_MoveAcrossCombiningCluster(t *testing.T) {
	b := newLineBuffer()
	for _, r := range "e\u0301x" {
		b.Insert(r)
	}

	b.MoveLeft()
	b.MoveLeft()
	b.Insert('A')

	if got := b.String(); got != "Ae\u0301x" {
		t.Fatalf("expected Aéx, got %q", got)
	}
}

func TestLineBuffer_MoveToStartMoveToEnd(t *testing.T) {
	b := newLineBuffer()
	for _, r := range "a👨‍👩‍👧‍👦e\u0301" {
		b.Insert(r)
	}

	b.MoveToStart()
	b.Insert('X')
	b.MoveToEnd()
	b.Insert('Y')

	if got := b.String(); got != "Xa👨‍👩‍👧‍👦e\u0301Y" {
		t.Fatalf("expected Xa👨‍👩‍👧‍👦éY, got %q", got)
	}
}

func TestLineBuffer_DeleteEmojiZWJCluster(t *testing.T) {
	b := newLineBuffer()
	for _, r := range "A👨‍👩‍👧‍👦B" {
		b.Insert(r)
	}

	b.MoveToStart()
	b.MoveRight()
	b.Delete()

	if got := b.String(); got != "AB" {
		t.Fatalf("expected AB, got %q", got)
	}
}

func TestLineBuffer_DeleteCombiningCluster(t *testing.T) {
	b := newLineBuffer()
	for _, r := range "Ae\u0301B" {
		b.Insert(r)
	}

	b.MoveToStart()
	b.MoveRight()
	b.Delete()

	if got := b.String(); got != "AB" {
		t.Fatalf("expected AB, got %q", got)
	}
}
