package app

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"sync"
	"time"

	"gopkg.in/natefinch/lumberjack.v2"
)

type AuditEntry struct {
	Time         string `json:"time"`
	User         string `json:"user"`
	Action       string `json:"action"`
	Path         string `json:"path,omitempty"`
	Source       string `json:"source,omitempty"`
	Dest         string `json:"dest,omitempty"`
	IP           string `json:"ip,omitempty"`
	UserAgent    string `json:"ua,omitempty"`
	SessionID    string `json:"sid,omitempty"`
	RequestID    string `json:"rid,omitempty"`
	LinesChanged int    `json:"lines_changed,omitempty"`
	Query        string `json:"query,omitempty"`
	Replace      string `json:"replace,omitempty"`
	FilesChanged int    `json:"files_changed,omitempty"`
	FilesMatched int    `json:"files_matched,omitempty"`
	Outcome      string `json:"outcome,omitempty"`
	Error        string `json:"error,omitempty"`
	Note         string `json:"note,omitempty"`
}

type AuditWriter struct {
	mu  sync.Mutex
	w   io.Writer
	enc *json.Encoder
}

func NewAuditWriter(path string) (*AuditWriter, error) {
	if path == "" {
		return &AuditWriter{w: io.Discard, enc: json.NewEncoder(io.Discard)}, nil
	}
	lj := &lumberjack.Logger{
		Filename:   path,
		MaxSize:    100,
		MaxBackups: 7,
		MaxAge:     28,
		Compress:   true,
		LocalTime:  true,
	}
	enc := json.NewEncoder(lj)
	return &AuditWriter{w: lj, enc: enc}, nil
}

func (a *AuditWriter) Write(entry AuditEntry) {
	if a == nil {
		return
	}
	entry.Time = time.Now().Format(time.RFC3339)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.enc.Encode(entry); err != nil {
		log.Printf("audit write error: %v", err)
	}
}

func (a *AuditWriter) ReadEntries(filter func(AuditEntry) bool, limit int) ([]AuditEntry, error) {
	if a == nil {
		return nil, nil
	}
	// Best-effort: read current log file via the lumberjack filename.
	lj, ok := a.w.(*lumberjack.Logger)
	if !ok {
		return nil, nil
	}
	f, err := os.Open(lj.Filename)
	if err != nil {
		return nil, nil
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	var all []AuditEntry
	for {
		var e AuditEntry
		if err := dec.Decode(&e); err != nil {
			if err == io.EOF {
				break
			}
			break
		}
		if filter == nil || filter(e) {
			all = append(all, e)
		}
	}
	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, nil
}
