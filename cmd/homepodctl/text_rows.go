package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Quote only fields that would split a row or column. Leave ordinary text,
// including spaces, quotes and backslashes, unchanged. JSON bypasses this.
func textCell(value string) string {
	if strings.ContainsAny(value, "\t\r\n") {
		return strconv.Quote(value)
	}
	return value
}

func tableCell(value string) string {
	// tabwriter also interprets vertical tabs, form feeds and the escape byte.
	if strings.ContainsAny(value, "\v\f") || strings.IndexByte(value, 0xff) >= 0 {
		return strconv.Quote(value)
	}
	return textCell(value)
}

func joinCells(values []string, separator string, format func(string) string) string {
	var row strings.Builder
	for i, value := range values {
		if i > 0 {
			row.WriteString(separator)
		}
		row.WriteString(format(value))
	}
	return row.String()
}

func outputWithVolume(name string, volume int) string {
	return fmt.Sprintf("%s(vol=%d)", textCell(name), volume)
}

func checkTableOutput(err error) {
	if err != nil {
		die(&stdoutError{cause: err, code: exitGeneric})
	}
}
