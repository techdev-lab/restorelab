package report

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"os"
	"time"
)

//go:embed template.html
var templateSource string

// htmlTemplate is parsed once at package initialization. A parse
// error here is a programming mistake, so we panic.
var htmlTemplate = template.Must(
	template.New("report").Funcs(templateFuncs()).Parse(templateSource),
)

// templateFuncs returns the custom functions used in template.html.
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"statusClass": func(s Status) string {
			switch s {
			case StatusPass:
				return "pass"
			case StatusFail:
				return "fail"
			case StatusWarning:
				return "warning"
			case StatusNotRun:
				return "not_run"
			case StatusSkipped:
				return "skipped"
			default:
				return "not_run"
			}
		},
		"formatTime": func(t time.Time) string {
			if t.IsZero() {
				return "-"
			}
			return t.Format("2006-01-02 15:04:05 UTC")
		},
		"formatDuration": func(ms int64) string {
			if ms <= 0 {
				return "-"
			}
			d := time.Duration(ms) * time.Millisecond
			return d.Round(time.Millisecond).String()
		},
		"formatBytes": func(n int64) string {
			const unit = 1024
			if n < unit {
				return fmt.Sprintf("%d B", n)
			}
			units := []string{"KiB", "MiB", "GiB", "TiB"}
			val := float64(n)
			for _, u := range units {
				val /= unit
				if val < unit {
					return fmt.Sprintf("%.2f %s", val, u)
				}
			}
			return fmt.Sprintf("%.2f PiB", val/unit)
		},
	}
}

// WriteHTML renders the report as HTML to w.
func (r *Report) WriteHTML(w io.Writer) error {
	var buf bytes.Buffer
	if err := htmlTemplate.Execute(&buf, r); err != nil {
		return fmt.Errorf("render HTML report: %w", err)
	}
	if _, err := w.Write(buf.Bytes()); err != nil {
		return fmt.Errorf("write HTML: %w", err)
	}
	return nil
}

// WriteHTMLFile renders the report to the given file path. The
// file is written with mode 0600.
func (r *Report) WriteHTMLFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer f.Close()

	if err := r.WriteHTML(f); err != nil {
		return err
	}
	return f.Sync()
}
