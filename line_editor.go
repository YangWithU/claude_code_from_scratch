package main

import (
	"github.com/mattn/go-runewidth"
	"github.com/rivo/uniseg"
)

type lineBuffer struct {
	text   string
	cursor int
}

func newLineBuffer() *lineBuffer {
	return &lineBuffer{
		text:   "",
		cursor: 0,
	}
}

func (l *lineBuffer) MoveLeft() {
	if l.cursor > 0 {
		l.cursor--
	}
}

func (l *lineBuffer) MoveRight() {
	if l.cursor < len(splitGraphemes(l.text)) {
		l.cursor++
	}
}

func (l *lineBuffer) MoveToStart() {
	l.cursor = 0
}

func (l *lineBuffer) MoveToEnd() {
	l.cursor = len(splitGraphemes(l.text))
}

func (l *lineBuffer) Insert(r rune) {
	clusters := splitGraphemes(l.text)
	if l.cursor < 0 {
		l.cursor = 0
	}
	if l.cursor > len(clusters) {
		l.cursor = len(clusters)
	}

	before := joinGraphemes(clusters[:l.cursor])
	after := joinGraphemes(clusters[l.cursor:])
	inserted := string(r)
	newText := before + inserted + after

	l.text = newText
	l.cursor = graphemeCount(before + inserted)
}

func (l *lineBuffer) Backspace() {
	if l.cursor == 0 {
		return
	}

	clusters := splitGraphemes(l.text)
	if l.cursor > len(clusters) {
		l.cursor = len(clusters)
	}

	deleteAt := l.cursor - 1
	clusters = append(clusters[:deleteAt], clusters[deleteAt+1:]...)
	l.text = joinGraphemes(clusters)
	l.cursor--
}

func (l *lineBuffer) Delete() {
	clusters := splitGraphemes(l.text)
	if l.cursor < 0 {
		l.cursor = 0
	}
	if l.cursor >= len(clusters) {
		return
	}

	clusters = append(clusters[:l.cursor], clusters[l.cursor+1:]...)
	l.text = joinGraphemes(clusters)
}

func (l *lineBuffer) String() string {
	return l.text
}

func (l *lineBuffer) tailDisplayWidth() int {
	clusters := splitGraphemes(l.text)
	if l.cursor >= len(clusters) {
		return 0
	}
	return runewidth.StringWidth(joinGraphemes(clusters[l.cursor:]))
}

func splitGraphemes(s string) []string {
	if s == "" {
		return nil
	}

	graphemes := uniseg.NewGraphemes(s)
	result := make([]string, 0)
	for graphemes.Next() {
		result = append(result, graphemes.Str())
	}
	return result
}

func joinGraphemes(clusters []string) string {
	if len(clusters) == 0 {
		return ""
	}
	out := ""
	for _, cluster := range clusters {
		out += cluster
	}
	return out
}

func graphemeCount(s string) int {
	return len(splitGraphemes(s))
}
