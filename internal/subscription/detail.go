package subscription

import (
	"strconv"
	"strings"
)

// Detail keeps missing usage counters distinct from reported zeroes.
type Detail struct {
	Source                          string
	Upload, Download, Total, Expire *int64
	UpdateHours                     int
	UpdatedAt                       int64
}

func ParseDetail(source, header string) Detail {
	d := Detail{Source: source}
	for _, part := range strings.Split(header, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || n < 0 {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "upload":
			d.Upload = &n
		case "download":
			d.Download = &n
		case "total":
			if n > 0 {
				d.Total = &n
			}
		case "expire":
			if n > 0 && n <= 253402300799 {
				d.Expire = &n
			}
		}
	}
	return d
}
